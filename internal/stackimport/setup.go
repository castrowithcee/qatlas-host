package stackimport

import (
	"cmp"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// What the import does with a route or a port of the old host. StateUnchecked is set up unless root finds something
// against it; StateClosed is a port the old firewall did not open, so there is nothing to do.
const (
	StateSetUp       = "set-up"
	StateThere       = "there"
	StateConflict    = "conflict"
	StateNotPossible = "not-possible"
	StateUnchecked   = "unchecked"
	StateClosed      = "closed"
)

// The codes of the reasons of every state but StateSetUp.
const (
	RouteThere       = "route-there"
	RouteTaken       = "route-taken"
	RouteLabels      = "route-labels"
	RouteInvalid     = "route-invalid"
	RouteNoPort      = "route-no-port"
	RouteService     = "route-service"
	RouteNoProxy     = "route-no-proxy"
	RouteUnreadable  = "route-unreadable"
	RouteRootless    = "route-rootless"
	PortThere        = "port-there"
	PortClosed       = "port-closed"
	PortUnknown      = "port-unknown"
	PortNotPublished = "port-not-published"
	PortNoFirewall   = "port-no-firewall"
	PortUnreadable   = "port-unreadable"
)

// Outcome is what the import does: the state and, unless it is StateSetUp, why and what a person can do. Detail is what
// this host says to it, and Command sets it up by hand.
type Outcome struct {
	State   string `json:"state"`
	Code    string `json:"code,omitempty"`
	Why     string `json:"why,omitempty"`
	Fix     string `json:"fix,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Command string `json:"command,omitempty"`
}

// Route is a domain of the old host that led to a service of the stack. DNS and Addresses are where its record points,
// looked up for a certificate from an ACME server only.
type Route struct {
	Domain  string `json:"domain"`
	Service string `json:"service"`
	Port    int    `json:"port,omitempty"`
	Cert    string `json:"cert,omitempty"`
	Outcome
	DNS       netshow.DNSState `json:"dns,omitempty"`
	Addresses []string         `json:"dns_addresses,omitempty"`
}

// Port is a published port. Open says the old firewall let everyone reach it, Reason is the reason it opens for here.
type Port struct {
	Service string `json:"service"`
	Port    int    `json:"port"`
	Open    bool   `json:"open"`
	Reason  string `json:"reason,omitempty"`
	Outcome
}

// LooksUpDNS tells whether the route gets a certificate that needs its DNS record to point to this host.
func (r Route) LooksUpDNS() bool {
	return r.Cert == routes.CertACME && (r.pending() || r.Code == RouteNoProxy)
}

// pending tells whether the import sets it up as far as is known.
func (o Outcome) pending() bool { return o.State == StateSetUp || o.State == StateUnchecked }

var outcomes = map[string]Outcome{
	RouteThere:      {State: StateThere, Why: "this host has the same route already", Fix: "If the domain does not reach the stack, remove the route and add it again."},
	RouteTaken:      {State: StateConflict, Why: "the domain has another route on this host", Fix: "Remove that route or give it another domain, then add this one."},
	RouteLabels:     {State: StateConflict, Why: "the labels of another stack or container on this host lead the domain elsewhere", Fix: "Remove the labels, then add the route."},
	RouteInvalid:    {State: StateNotPossible, Why: "the archive names no usable domain, service, port or certificate for it", Fix: "Look at the route on the old host and add it by hand with 'sudo qhost route add'."},
	RouteNoPort:     {State: StateNotPossible, Why: "the archive does not name the port or the certificate of the route", Fix: "Look them up on the old host with 'qhost route list', then add the route with its port."},
	RouteService:    {State: StateNotPossible, Why: "the compose files of the stack have no such service", Fix: "Add a route to a service the stack has with 'sudo qhost route add'."},
	RouteNoProxy:    {State: StateNotPossible, Why: "this host has no reverse proxy of qhost", Fix: "Install one with 'sudo qhost software install traefik' or 'sudo qhost software install caddy', before the import or after it, then add the route."},
	RouteUnreadable: {State: StateUnchecked, Why: "the list of routes of this host cannot be read, so nobody can tell whether the domain is free", Fix: "The import looks again as root before it adds the route."},
	RouteRootless: {State: StateNotPossible, Why: "the stack goes into a rootless engine, which the reverse proxy reaches only through a port of the host",
		Fix: "Add the route to the port by hand once the stack runs."},
	PortThere:        {State: StateThere, Why: "the firewall of this host has the port open already"},
	PortClosed:       {State: StateClosed, Why: "the firewall of the old host did not have it open, so it stays as it is"},
	PortUnknown:      {State: StateNotPossible, Why: "the export could not read whether the firewall of the old host had it open", Fix: "Open the port by hand if it has to be reached from outside."},
	PortNotPublished: {State: StateNotPossible, Why: "the compose files do not publish this port to the outside, and only ports of the stack are opened", Fix: "Check on the old host what the port is for."},
	PortNoFirewall:   {State: StateNotPossible, Why: "Qatlas Host does not lead the firewall of this host", Fix: "Turn on ufw or firewalld with 'sudo qhost host apply " + hostchange.ActionFirewallEnable + " --confirm', or open the port in the firewall you use."},
	PortUnreadable:   {State: StateUnchecked, Why: "the ports the firewall has open cannot be read", Fix: "The import looks again as root before it opens the port."},
}

func (o *Outcome) set(code, detail string) {
	was := o.Command
	*o = outcomes[code]
	if o.Code, o.Detail = code, detail; o.State != StateThere && o.State != StateClosed {
		o.Command = was
	}
}

// hostPorts reads the services of the stack and the ports of the host they publish. A variable that secrets.env may set
// is not certain.
func (p *Preview) hostPorts(st stacks.Stack, d *definitions) {
	for _, s := range st.Ports {
		p.services = append(p.services, s.Service)
	}
	st.Env = maps.Clone(st.Env)
	maps.DeleteFunc(st.Env, func(k, _ string) bool { _, secret := d.secrets[k]; return secret || d.secretsUnclear })
	complete := false
	if p.bindings, complete = stacks.HostBindings(st); !complete {
		p.notChecked("ports", "the compose files publish ports that are not certain, such as one of a variable, so nobody can tell whether they are free")
	}
}

// oldHost adds the routes and ports of the manifest with what can be told without this host. Only a route to a service
// of the stack and an open port it publishes can be set up, whatever the manifest says.
func (p *Preview) oldHost(m stackarchive.Manifest) {
	for _, r := range m.Routes {
		p.Routes = append(p.Routes, p.route(r))
	}
	unknown := slices.ContainsFunc(m.NotChecked, func(n stackarchive.Issue) bool { return n.Code == control.StackMoveFirewall })
	for _, x := range m.Ports {
		// Two services can publish one port on two addresses; the firewall knows the port only.
		at := slices.IndexFunc(p.Ports, func(o Port) bool { return o.Port == x.Port })
		if at < 0 {
			p.Ports = append(p.Ports, p.port(x, unknown))
		} else if !p.Ports[at].Open && x.Open {
			p.Ports[at] = p.port(x, unknown)
		}
	}
}

func (p *Preview) route(a stackarchive.Route) Route {
	r := Route{Domain: a.Domain, Service: a.Service, Port: a.Port, Cert: a.Cert, Outcome: Outcome{State: StateSetUp}}
	lacks := a.Port == 0 || a.Cert == ""
	target := routes.Target{Kind: routes.KindStack, Stack: p.Stack, Service: a.Service, Port: a.Port}
	if lacks {
		target.Port = 1
	}
	good, err := routes.Route{Domain: a.Domain, Cert: cmp.Or(a.Cert, routes.CertACME), Target: target}.Check()
	if err != nil {
		r.set(RouteInvalid, err.Error())
		return r
	}
	r.Domain = good.Domain
	port := strconv.Itoa(a.Port)
	if lacks {
		port = "<port>"
	}
	r.Command = "sudo qhost route add " + r.Domain + " stack " + p.Stack + " " + r.Service + " " + port + " --cert " + good.Cert + " --confirm && sudo qhost stack deploy " + p.Stack
	if p.Rootless() {
		r.Command = "sudo qhost route add " + r.Domain + " host " + port + " --cert " + good.Cert + " --confirm"
	}
	switch {
	case !slices.Contains(p.services, r.Service):
		r.set(RouteService, "")
		r.Command = ""
	case p.Rootless():
		r.set(RouteRootless, "")
	case lacks:
		r.set(RouteNoPort, "")
	}
	return r
}

func (p *Preview) port(a stackarchive.Port, unknown bool) Port {
	x := Port{Service: a.Service, Port: a.Port, Open: a.Open, Outcome: Outcome{State: StateSetUp}}
	if !a.Open && !unknown {
		x.set(PortClosed, "")
		return x
	}
	published := slices.ContainsFunc(p.bindings, func(b stacks.HostBinding) bool {
		return !b.Loopback() && b.Protocol == "tcp" && b.From <= a.Port && a.Port <= b.To
	})
	if !published {
		x.set(PortNotPublished, "")
		return x
	}
	reason, err := hostchange.FirewallReason(a.Reason)
	if err != nil {
		reason = "stack " + p.Stack
	}
	x.Command = hostchange.Command{Argv: append([]string{"sudo", "qhost", "host", "apply"}, append(openAction(a.Port, reason), "--confirm")...)}.Display()
	if a.Open {
		x.Reason = reason
	} else {
		x.set(PortUnknown, "")
	}
	return x
}

func openAction(port int, reason string) []string {
	return []string{hostchange.ActionFirewallOpen, strconv.Itoa(port), "tcp", reason}
}

// Host is what this host says to the routes and ports of the old one. An error leaves its part unchecked.
type Host struct {
	Routes    routes.List
	RoutesErr error
	// Found are the labels of the stacks and containers that lead a domain.
	Found []routefound.Found
	Proxy bool
	// Firewall tells why qhost does not change the firewall, nil when it does.
	Firewall error
	Open     []hostfirewall.OpenPort
	OpenErr  error
	// Unprivileged is the first port a user without rights may listen on.
	Unprivileged int
	// Listening are the sockets of the host and the ports of its containers.
	Listening []firewall.Port
}

// AddHost adds what this host says: what becomes of each route and port, and a block for a port the stack needs that is
// taken. It may be called again with a later look at the host on the preview it was first called on.
func (p Preview) AddHost(h Host) Preview {
	p.Routes, p.Ports, p.Blocks, p.NotChecked = slices.Clone(p.Routes), slices.Clone(p.Ports), slices.Clone(p.Blocks), slices.Clone(p.NotChecked)
	seen := map[string]bool{}
	for i := range p.Routes {
		r := &p.Routes[i]
		if r.State == StateSetUp {
			p.routeOn(h, r, seen[r.Domain])
		}
		seen[r.Domain] = true
	}
	for i := range p.Ports {
		if x := &p.Ports[i]; x.State == StateSetUp {
			portOn(h, x)
		}
	}
	p.takenPorts(h.Listening)
	p.lowPorts(h.Unprivileged)
	return p.clean()
}

// lowPorts names the ports that a rootless engine publishes only when the host lets its user, which qhost never changes.
func (p *Preview) lowPorts(first int) {
	if !p.Rootless() {
		return
	}
	var low []string
	for _, b := range p.bindings {
		if b.From < first && b.From > 0 {
			low = append(low, fmt.Sprintf("%s: port %d/%s", b.Service, b.From, b.Protocol))
		}
	}
	p.unclear("low-ports", fmt.Sprintf("this host lets users listen only on ports from %d on (net.ipv4.ip_unprivileged_port_start), so the rootless engine may not be able to publish these", first), low)
}

// AddDNS adds the lookups of the domains whose route LooksUpDNS.
func (p Preview) AddDNS(list []netshow.NameCheck) Preview {
	p.Routes = slices.Clone(p.Routes)
	for i := range p.Routes {
		r := &p.Routes[i]
		for _, n := range list {
			if n.Name != r.Domain || !r.LooksUpDNS() {
				continue
			}
			r.DNS, r.Addresses = n.State, nil
			for _, a := range n.Addrs {
				r.Addresses = append(r.Addresses, a.String())
			}
		}
	}
	return p.clean()
}

func (p *Preview) routeOn(h Host, r *Route, twice bool) {
	at := slices.IndexFunc(h.Routes.Routes, func(o routes.Route) bool { return o.Domain == r.Domain })
	label := slices.IndexFunc(h.Found, func(f routefound.Found) bool {
		return f.Stack != p.Stack && slices.Contains(f.Domains(), r.Domain)
	})
	want := routes.Route{Domain: r.Domain, Cert: r.Cert, Target: routes.Target{Kind: routes.KindStack, Stack: p.Stack, Service: r.Service, Port: r.Port}}
	switch {
	case twice:
		r.set(RouteTaken, "the archive names the domain twice")
	case at >= 0 && h.Routes.Routes[at] == want:
		r.set(RouteThere, "")
	case at >= 0:
		r.set(RouteTaken, targetText(h.Routes.Routes[at].Target))
	case label >= 0:
		f := h.Found[label]
		r.set(RouteLabels, strings.TrimSpace("stack "+f.Stack+" "+f.Service+" "+f.Container))
	case !h.Proxy:
		r.set(RouteNoProxy, "")
	case h.RoutesErr != nil:
		r.set(RouteUnreadable, h.RoutesErr.Error())
	}
}

func targetText(t routes.Target) string {
	if t.Kind == routes.KindHost {
		return fmt.Sprintf("it leads to port %d of the host", t.Port)
	}
	return fmt.Sprintf("it leads to the service %s of the stack %s", t.Service, t.Stack)
}

func portOn(h Host, x *Port) {
	at := slices.IndexFunc(h.Open, func(o hostfirewall.OpenPort) bool { return o.Port == x.Port && o.Protocol == "tcp" })
	switch {
	case h.Firewall != nil:
		x.set(PortNoFirewall, h.Firewall.Error())
	case at >= 0:
		x.set(PortThere, h.Open[at].Reason)
	case h.OpenErr != nil:
		x.set(PortUnreadable, h.OpenErr.Error())
	}
}

// takenPorts blocks the import when a port the stack publishes is taken: its first run would fail.
func (p *Preview) takenPorts(listening []firewall.Port) {
	var taken []string
	for _, b := range p.bindings {
		at := slices.IndexFunc(listening, func(l firewall.Port) bool {
			return !b.Profiled && l.Protocol == b.Protocol && b.From <= l.Port && l.Port <= b.To && sameAddress(b.IP, l.Address)
		})
		if at < 0 {
			continue
		}
		l := listening[at]
		who := strings.TrimSpace(cmp.Or(l.Container, l.Service))
		text := fmt.Sprintf("%s: port %d/%s", b.Service, l.Port, l.Protocol)
		if who != "" {
			text += " (" + who + ")"
		}
		if !slices.Contains(taken, text) {
			taken = append(taken, text)
		}
	}
	if len(taken) > 0 {
		p.block(BlockPortTaken, "a port that the stack publishes is taken on this host already, so the stack could not start", "Stop what uses the port, or change the port on the old host and export the stack again.", taken...)
	}
}

// sameAddress tells whether a port on the address want of a compose file, empty for every address, and one on the address
// have of a socket cannot both be there. An address that cannot be read counts as every address.
func sameAddress(want, have string) bool {
	if want == "localhost" {
		want = "127.0.0.1"
	}
	a, errA := netip.ParseAddr(strings.Trim(want, "[]"))
	b, errB := netip.ParseAddr(strings.Trim(have, "[]"))
	if errA != nil || errB != nil {
		return true
	}
	a, b = a.Unmap(), b.Unmap()
	// A socket on :: takes IPv4 as well.
	covers := func(x, y netip.Addr) bool { return x.IsUnspecified() && (x.Is6() || y.Is4()) }
	return a == b || covers(a, b) || covers(b, a)
}

// Setup is the preview of the routes and ports in the form of the action: what it sets up and what it leaves.
func (p Preview) Setup() []hostchange.StackImportSetup {
	var out []hostchange.StackImportSetup
	for _, r := range p.Routes {
		out = append(out, setupOf(hostchange.SetupRoute, r.Domain, r.Outcome,
			[]string{hostchange.ActionRouteAdd, r.Domain, r.Cert, routes.KindStack, p.Stack, r.Service, strconv.Itoa(r.Port)}))
	}
	for _, x := range p.Ports {
		if x.State != StateClosed {
			out = append(out, setupOf(hostchange.SetupPort, strconv.Itoa(x.Port)+"/tcp", x.Outcome, openAction(x.Port, x.Reason)))
		}
	}
	return out
}

func setupOf(kind, name string, o Outcome, action []string) hostchange.StackImportSetup {
	s := hostchange.StackImportSetup{Kind: kind, Name: name, Result: hostchange.SetupNot, Reason: o.Why, Command: o.Command}
	if o.Detail != "" {
		s.Reason += " (" + o.Detail + ")"
	}
	if o.State == StateThere {
		s.Result = hostchange.SetupThere
	}
	if o.pending() {
		s.Action = action
	}
	return s
}
