package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// The route actions change the list of routes from a domain to an app, which lives in the stack repository of
// qhost, and write the files of the proxy from it. Root writes them and the deploy service commits them, as for
// the stacks of recipes, so the history is in Git. A route holds only validated values, no free text and no
// secret, so a proposal may name these actions. The firewall, Compose files of the user and the proxy's own
// stack stay as they are: only the folder of the routes in the proxy stack changes.
const (
	// ActionRouteAdd is "route.add <domain> <acme|internal> stack <stack> <service> <port>" or
	// "route.add <domain> <acme|internal> host <port>".
	ActionRouteAdd = "route.add"
	// ActionRouteRemove is "route.remove <domain>".
	ActionRouteRemove = "route.remove"
	// ActionRouteSync is "route.sync": the files of the proxy are made to match the list again.
	ActionRouteSync = "route.sync"

	stepRouteApply   = "route-apply"
	stepRouteRestore = "route-restore"
)

var routeSteps = map[string]bool{stepRouteApply: true, stepRouteRestore: true}

// routeGateway tells where a service on the host is reached from the proxy; Argv of the step never carries it.
var routeGateway routes.Gateway = routes.NoGateway

// SetRouteGateway sets how a route to a service on the host finds the address of the gateway of the proxy network.
func SetRouteGateway(g routes.Gateway) { routeGateway = g }

// RegisterRouteActions adds the route actions.
func RegisterRouteActions(r *Registry) error {
	for _, d := range []struct {
		id   string
		plan func([]string) (Plan, error)
	}{
		{ActionRouteAdd, planRouteAdd},
		{ActionRouteRemove, planRouteRemove},
		{ActionRouteSync, planRouteSync},
	} {
		if err := r.Register(Definition{ID: d.id,
			Plan:    func(args []string, _ []byte) (Plan, error) { return d.plan(args) },
			Inverse: inverseRoute, CutOff: cutOff(cutOffRoute)}); err != nil {
			return err
		}
	}
	return nil
}

// routeState is what the journal keeps of the list file: its content before the change.
type routeState struct {
	Existed bool   `json:"existed"`
	Content string `json:"content"`
	// Firewall is the rule for the proxy that the action opened or deleted, nil when it left the firewall as it was.
	Firewall *routeRule `json:"firewall,omitempty"`
}

func parseRoute(args []string) (routes.Route, error) {
	bad := Argf("%s takes: <domain> <acme|internal> stack <stack> <service> <port>, or <domain> <acme|internal> host <port>", ActionRouteAdd)
	if len(args) < 4 {
		return routes.Route{}, bad
	}
	r := routes.Route{Domain: args[0], Cert: args[1], Target: routes.Target{Kind: args[2]}}
	rest := args[3:]
	if r.Target.Kind == routes.KindStack {
		if len(rest) != 3 {
			return routes.Route{}, bad
		}
		r.Target.Stack, r.Target.Service, rest = rest[0], rest[1], rest[2:]
	}
	if len(rest) != 1 {
		return routes.Route{}, bad
	}
	port, err := strconv.Atoi(rest[0])
	if err != nil {
		return routes.Route{}, Argf("the port %q is not a number", rest[0])
	}
	r.Target.Port = port
	c, err := r.Check()
	if err != nil {
		return routes.Route{}, Argf("%v", err)
	}
	return c, nil
}

func planRouteAdd(args []string) (Plan, error) {
	r, err := parseRoute(args)
	if err != nil {
		return Plan{}, err
	}
	what, join := fmt.Sprintf("port %d on the host", r.Target.Port), ""
	if r.Target.Kind == routes.KindStack {
		what = fmt.Sprintf("service %s of the stack %s, port %d", r.Target.Service, r.Target.Stack, r.Target.Port)
		join = fmt.Sprintf(" The service joins a network of its own with the proxy, %s, which no other stack is in, and the proxy joins "+
			"that network through the file %s of its stack. The join takes effect when %s is next rolled out ('qhost stack deploy %s'), "+
			"the proxy's when its stack is.", routes.NetworkName(r.Target.Stack), routes.OverrideFile, r.Target.Stack, r.Target.Stack)
	}
	fw := " Nothing in the firewall or in your Compose files changes."
	if r.Target.Kind == routes.KindHost {
		gw, _ := routes.ProxyGateway()
		join = fmt.Sprintf(" The proxy reaches the service on %s, the host as seen from the network %s of the proxy stack.", gw, routes.ProxySubnet)
		how := fmt.Sprintf("in ufw for the network %s only (ufw allow from, with the comment %q)", routes.ProxySubnet, routeReason(r.Domain))
		if routeFirewall().leading() == fwFirewalld {
			how = fmt.Sprintf("in firewalld for the network %s only (a rich rule of the default zone, in the running firewall and in the permanent "+
				"configuration; the reason %q goes into %s, where the port has none yet)", routes.ProxySubnet, routeReason(r.Domain), hostfirewall.ReasonsFile)
		}
		fw = fmt.Sprintf(" qhost also opens port %d (tcp) %s, so that nothing else can reach the port from outside. Your Compose files do not change.", r.Target.Port, how)
	}
	p := routePlan(fmt.Sprintf("Add the route from %s to %s (certificate: %s) to the list of routes in the stack repository, "+
		"write its file in the folder of the proxy stack (dynamic/ for Traefik, routes/ for Caddy), and let the deploy service "+
		"commit both. Traefik reads the file by itself; for Caddy, qhost runs 'caddy reload' in its container (docker compose exec), "+
		"which makes Caddy read its files again without dropping connections.%s%s", r.Domain, what, r.Cert, join, fw),
		append([]string{"add"}, args...))
	if r.Target.Kind == routes.KindHost {
		p = (&routeHost{h: routeFirewall(), domain: r.Domain, port: r.Target.Port}).wrap(p)
	}
	return p, nil
}

func planRouteRemove(args []string) (Plan, error) {
	if len(args) != 1 {
		return Plan{}, Argf("%s takes the domain of the route", ActionRouteRemove)
	}
	d, err := routes.ValidDomain(args[0])
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	p := routePlan(fmt.Sprintf("Remove the route for %s from the list of routes, remove its file for the proxy that qhost wrote (and have Caddy reload), "+
		"and let the deploy service commit both. When it was the last route to its stack, the proxy leaves the network of that stack. "+
		"The app and its network stay. When it led to a port on the host and no other route uses that port, qhost also deletes the "+
		"rule of the firewall, ufw or firewalld, that opened the port for the proxy network (the command is shown when it runs).", d), []string{"remove", d})
	return (&routeHost{h: routeFirewall(), remove: true, domain: d}).wrap(p), nil
}

func planRouteSync(args []string) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no arguments", ActionRouteSync)
	}
	return routePlan("Write the files for the proxy (Traefik or Caddy, whichever has a stack) again from the list of routes, remove files "+
		"that qhost wrote for routes that are gone, have Caddy reload, and let the deploy service commit them.", []string{"sync"}), nil
}

func routePlan(sentence string, op []string) Plan {
	return Plan{
		Sentence: sentence,
		Commands: []Command{{Argv: append([]string{stepRouteApply}, op...), Builtin: true}},
		// The step writes files one after the other; the inverse puts the list back whatever was done.
		PartialSteps: true,
		Capture: func(context.Context) (json.RawMessage, error) {
			data, err := routes.ReadFile(routeListPath())
			if err != nil {
				return nil, err
			}
			return json.Marshal(routeState{Existed: data != nil, Content: string(data)})
		},
		Check: func(ctx context.Context) error { return checkRoutesCommitted(ctx) },
	}
}

func inverseRoute(prev json.RawMessage) (Plan, error) {
	var st routeState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	// The previous content is what the list was; it is checked again when the step restores it.
	if _, err := routes.Decode([]byte(st.Content)); err != nil {
		return Plan{}, fmt.Errorf("the recorded list of routes is not usable: %w", err)
	}
	rule, ruleCheck, err := st.undoRule(routeFirewall())
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: "Put the list of routes back as it was, write the files for the proxy from it, and let the deploy service commit them. " +
			"If the route changed the firewall rule for the proxy network, that is taken back too.",
		Commands: append([]Command{{Argv: []string{stepRouteRestore}, Builtin: true, Secret: prev, SecretLabel: "<previous list of routes>"}}, rule...),
		Check: func(ctx context.Context) error {
			if err := checkRoutesCommitted(ctx); err != nil || ruleCheck == nil {
				return err
			}
			return ruleCheck(ctx)
		},
	}, nil
}

// checkRoutesCommitted says the list and the files of the proxy are committed.
func checkRoutesCommitted(ctx context.Context) error {
	left, err := stackService.Changed(ctx, recipe.StackRoot, routeFiles())
	if err != nil || len(left) > 0 {
		return fmt.Errorf("the deploy service did not commit the list of routes and the files of the proxy: %v %v", left, err)
	}
	return nil
}
