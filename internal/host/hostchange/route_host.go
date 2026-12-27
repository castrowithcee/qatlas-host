package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// A route to a service on the host reaches it on the gateway of the network of the proxy, so the firewall must let that
// network in on the port, and no other sender: ufw here, firewalld in route_firewalld.go. route.add opens the port for routes.ProxySubnet as part of its steps, route.remove
// closes it when no other route to the host uses the port, and an undo does the opposite of what the action did.

// routeReasonPrefix starts the comment of every rule a route opens; route.remove closes only rules that carry it.
const routeReasonPrefix = "reverse proxy route to "

// routeFirewall is the firewall the route actions change; tests replace it.
var routeFirewall = DefaultFirewallHost

// hostAddrs reads the addresses of the network interfaces; tests replace it.
var hostAddrs = net.InterfaceAddrs

// routeRule is the rule a route action opened or closed, as the journal keeps it for the undo.
type routeRule struct {
	Rule fromRule `json:"rule"`
	// Op is "open" when the action opened the rule and "close" when it deleted it.
	Op string `json:"op"`
	// Zone and Layers are the zone and the configurations of firewalld that the action changed, empty for ufw.
	Zone   string   `json:"zone,omitempty"`
	Layers []string `json:"layers,omitempty"`
	// OnlyReason says of an action that did not finish that every configuration is as before, see cutOffRoute.
	OnlyReason bool `json:"only_reason,omitempty"`
}

func routeRuleOf(port int, reason string) fromRule {
	return fromRule{CIDR: routes.ProxySubnet, Port: port, Protocol: "tcp", Reason: reason}
}

func routeReason(domain string) string {
	if r := routeReasonPrefix + domain; len(r) <= MaxFirewallReason {
		return r
	}
	return routeReasonPrefix + "a service on the host"
}

// proxySubnetClash says whether an address of the host lies in the subnet of the proxy network without being the
// gateway of that network itself: a network that the host or Docker uses already, which would take the answers away.
func proxySubnetClash(addrs []net.Addr) error {
	subnet := netip.MustParsePrefix(routes.ProxySubnet)
	gw, _ := routes.ProxyGateway()
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if !ok {
			continue
		}
		ones, _ := n.Mask.Size()
		p := netip.PrefixFrom(ip.Unmap(), ones)
		if p.Overlaps(subnet) && !(p.Addr().String() == gw && p.Bits() == subnet.Bits()) {
			return Refusef("the network %s of the proxy overlaps %s, which this host uses already; qhost does not open the firewall for a network "+
				"it cannot tell from that one. Free the range or change the network of the proxy stack first", routes.ProxySubnet, p)
		}
	}
	return nil
}

// routeHost adds the firewall rule for a route to the host to its plan.
type routeHost struct {
	h      FirewallHost
	remove bool
	domain string
	port   int
	rule   *routeRule
}

// wrap makes p open or close the rule: the state it captures holds what was done, and the commands are fixed after it.
func (c *routeHost) wrap(p Plan) Plan {
	step, capture, check := p.Commands, p.Capture, p.Check
	if !c.remove {
		r := routeRule{Rule: routeRuleOf(c.port, routeReason(c.domain)), Op: "open"}
		if c.h.leading() == fwFirewalld {
			r.Zone, r.Layers = zonePlaceholder, []string{layerRuntime, layerPermanent}
		}
		p.Commands = append(r.commands(c.h, true), step...)
	}
	p.Capture = func(ctx context.Context) (json.RawMessage, error) {
		raw, err := capture(ctx)
		if err != nil {
			return nil, err
		}
		var st routeState
		if err := json.Unmarshal(raw, &st); err != nil {
			return nil, err
		}
		if c.rule, err = c.decide(ctx); err != nil {
			return nil, err
		}
		st.Firewall = c.rule
		return json.Marshal(st)
	}
	p.Resolve = func(context.Context) ([]Command, error) {
		switch {
		case c.rule == nil:
			return step, nil
		case c.rule.Op == "open":
			return append(c.rule.commands(c.h, true), step...), nil
		}
		return append(append([]Command{}, step...), c.rule.commands(c.h, false)...), nil
	}
	p.Check = func(ctx context.Context) error {
		if err := check(ctx); err != nil {
			return err
		}
		if c.rule == nil {
			return nil
		}
		return c.rule.check(ctx, c.h, c.rule.Op == "open")
	}
	return p
}

// decide reads the host and returns the rule to open or close, nil when none changes.
func (c *routeHost) decide(ctx context.Context) (*routeRule, error) {
	if c.remove {
		return c.decideClose(ctx)
	}
	kind, err := c.h.backend(ctx)
	if err != nil {
		return nil, fmt.Errorf("a route to a service on the host needs the firewall rule for the proxy: %w", err)
	}
	addrs, err := hostAddrs()
	if err != nil {
		return nil, Refusef("the addresses of this host cannot be read: %v", err)
	}
	if err := proxySubnetClash(addrs); err != nil {
		return nil, err
	}
	if kind == fwFirewalld {
		return c.decideFirewalld(ctx, c.port)
	}
	rules, err := c.h.readFromRules()
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	want := routeRuleOf(c.port, routeReason(c.domain))
	if _, there := findFromRule(rules, want); there {
		return nil, nil
	}
	return &routeRule{Rule: want, Op: "open"}, nil
}

// lastHostPort returns the port of the host route of domain when no other host route uses it, else 0.
func lastHostPort(l routes.List, domain string) int {
	domain = strings.ToLower(domain)
	port := 0
	for _, r := range l.Routes {
		if r.Target.Kind == routes.KindHost && r.Domain == domain {
			port = r.Target.Port
		}
	}
	for _, r := range l.Routes {
		if r.Target.Kind == routes.KindHost && r.Target.Port == port && r.Domain != domain {
			return 0
		}
	}
	return port
}

// decideClose finds the rule of the route to remove, when no other route to the host uses its port.
func (c *routeHost) decideClose(ctx context.Context) (*routeRule, error) {
	data, err := routes.ReadFile(routeListPath())
	if err != nil {
		return nil, err
	}
	l, err := routes.Decode(data)
	if err != nil {
		return nil, err
	}
	port := lastHostPort(l, c.domain)
	if port == 0 {
		return nil, nil
	}
	kind, err := c.h.backend(ctx)
	if err != nil {
		return nil, nil // without a firewall that qhost leads there is no rule of qhost to delete
	}
	if kind == fwFirewalld {
		return c.decideFirewalld(ctx, port)
	}
	rules, err := c.h.readFromRules()
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	cur, there := findFromRule(rules, routeRuleOf(port, ""))
	if !there || !strings.HasPrefix(cur.Reason, routeReasonPrefix) {
		return nil, nil
	}
	if err := c.h.refuseSSHPort(ctx, port); err != nil {
		return nil, err
	}
	return &routeRule{Rule: cur, Op: "close"}, nil
}

// cutOffRoute leaves of the rule what the action still changes; the list goes back whatever was done.
func cutOffRoute(ctx context.Context, st *routeState) error {
	r := st.Firewall
	if r == nil {
		return nil
	}
	h := routeFirewall()
	if r.Zone == "" {
		if err := h.cutOffFrom(r.Op == "open")(ctx, &r.Rule); err != nil {
			st.Firewall = nil
		}
		return nil
	}
	there, err := h.richRuleLayers(ctx, r.Zone, r.Rule, r.Op == "open")
	if err != nil {
		return Refusef("the rules of the firewall cannot be read: %v", err)
	}
	left := slices.DeleteFunc(slices.Clone(r.Layers), func(l string) bool { return !slices.Contains(there, l) })
	if r.OnlyReason = len(left) == 0; !r.OnlyReason {
		r.Layers = left
	}
	return nil
}

// undoRule gives the commands that take back what the rule of a route did.
func (st routeState) undoRule(h FirewallHost) ([]Command, func(context.Context) error, error) {
	if st.Firewall == nil {
		return nil, nil, nil
	}
	r := *st.Firewall
	if err := r.usable(); err != nil {
		return nil, nil, err
	}
	open := r.Op == "close"
	return r.commands(h, open), func(ctx context.Context) error { return r.check(ctx, h, open) }, nil
}
