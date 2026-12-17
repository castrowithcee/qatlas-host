package stackimport

import (
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

const (
	shopDomain  = "shop.example.test"
	portCompose = "services:\n  db:\n    image: postgres:16\n    volumes: [\"pgdata:/d\"]\n    ports: [\"127.0.0.1:5432:5432\"]\n  web:\n    image: demo/web:1\n" +
		"    ports: [\"${WEB_PORT}:80\", \"9000-9002:9000-9002\", \"5353:53/udp\", \"${HIDDEN}:81\"]\nvolumes:\n  pgdata:\n  later:\n"
)

// portsPreview is the preview of a stack whose service web publishes 8080 and 9000 to 9002, with these routes and ports.
func portsPreview(t *testing.T, r []stackarchive.Route, x []stackarchive.Port) Preview {
	t.Helper()
	m := testManifest()
	m.Routes, m.Ports = r, x
	return previewOf(t, m, content(strings.Replace(portCompose, ", \"${HIDDEN}:81\"", "", 1), item{name: "stack/.env", data: "WEB_PORT=8080\n"}))
}

func shopRoute() stackarchive.Route {
	return stackarchive.Route{Domain: shopDomain, Service: "web", Port: 80, Cert: "acme"}
}

func openHost() Host { return Host{Proxy: true} }

func stackTarget(stack string) routes.Target {
	return routes.Target{Kind: routes.KindStack, Stack: stack, Service: "web", Port: 80}
}

func TestEveryStateOfARoute(t *testing.T) {
	list := func(r routes.Route) Host { return Host{Proxy: true, Routes: routes.List{Routes: []routes.Route{r}}} }
	label := func(stack string) Host {
		return Host{Proxy: true, Found: []routefound.Found{{Stack: stack, Service: "app", Rule: "Host(`" + shopDomain + "`)"}}}
	}
	for name, tc := range map[string]struct {
		h           Host
		state, code string
		detail      string
	}{
		"free":            {openHost(), StateSetUp, "", ""},
		"the same route":  {list(routes.Route{Domain: shopDomain, Cert: "acme", Target: stackTarget("shop")}), StateThere, RouteThere, ""},
		"another route":   {list(routes.Route{Domain: shopDomain, Cert: "acme", Target: stackTarget("blog")}), StateConflict, RouteTaken, "stack blog"},
		"to the host":     {list(routes.Route{Domain: shopDomain, Cert: "acme", Target: routes.Target{Kind: routes.KindHost, Port: 9000}}), StateConflict, RouteTaken, "port 9000 of the host"},
		"a foreign label": {label("blog"), StateConflict, RouteLabels, "stack blog app"},
		"its own label":   {label("shop"), StateSetUp, "", ""},
		"no proxy":        {Host{}, StateNotPossible, RouteNoProxy, ""},
		"not readable":    {Host{Proxy: true, RoutesErr: errors.New("permission denied")}, StateUnchecked, RouteUnreadable, "permission denied"},
	} {
		p := portsPreview(t, []stackarchive.Route{shopRoute()}, nil).AddHost(tc.h)
		r := p.Routes[0]
		if r.State != tc.state || r.Code != tc.code || !strings.Contains(r.Detail, tc.detail) || (r.Why == "") != (tc.code == "") || len(p.Blocks) != 0 {
			t.Errorf("%s: %+v, blocks %+v", name, r, p.Blocks)
		}
		want := "sudo qhost route add shop.example.test stack shop web 80 --cert acme --confirm && sudo qhost stack deploy shop"
		if (r.Command == want) != (tc.state != StateThere) || tc.state != StateThere && tc.state != StateSetUp && r.Fix == "" {
			t.Errorf("%s: the way by hand is %q, %q", name, r.Command, r.Fix)
		}
		action := p.Setup()[0].Action
		if set := tc.state == StateSetUp || tc.state == StateUnchecked; set != slices.Equal(action, []string{hostchange.ActionRouteAdd, shopDomain, "acme", "stack", "shop", "web", "80"}) || !set && action != nil {
			t.Errorf("%s: action %q", name, action)
		}
	}
}

func TestOnlyRoutesToOneServiceAreSetUp(t *testing.T) {
	list := []stackarchive.Route{shopRoute(), shopRoute(), shopRoute(), shopRoute()}
	list[0].Domain = "taken.example.test"
	list[0].Service = "db"
	list[2].Domain, list[2].Service = "db.example.test", "db"
	list[3].Domain = "www.example.test"
	h := openHost()
	h.Routes.Routes = []routes.Route{{Domain: "taken.example.test", Cert: "acme", Target: stackTarget("blog")}}
	p := portsPreview(t, list, nil).AddHost(h)
	var codes []string
	for _, r := range p.Routes {
		codes = append(codes, r.Code)
	}
	if want := []string{RouteTaken, "", RouteSecond, ""}; !slices.Equal(codes, want) {
		t.Errorf("codes %q, want %q", codes, want)
	}
	if s := p.Setup()[2]; s.Result != hostchange.SetupNot || s.Action != nil || !strings.Contains(s.Reason, "(web)") {
		t.Errorf("the route to the second service: %+v", s)
	}
}

func TestTheArchiveCannotNameAnyRoute(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*stackarchive.Route)
		code   string
	}{
		"a domain with a quote":     {func(r *stackarchive.Route) { r.Domain = "a`) || Host(`b.example.test" }, RouteInvalid},
		"a domain for the shell":    {func(r *stackarchive.Route) { r.Domain = "a.example.test;reboot" }, RouteInvalid},
		"a wildcard":                {func(r *stackarchive.Route) { r.Domain = "*.example.test" }, RouteInvalid},
		"a service for the shell":   {func(r *stackarchive.Route) { r.Service = "web;reboot" }, RouteInvalid},
		"a service it has not":      {func(r *stackarchive.Route) { r.Service = "admin" }, RouteService},
		"a certificate":             {func(r *stackarchive.Route) { r.Cert = "none" }, RouteInvalid},
		"a port":                    {func(r *stackarchive.Route) { r.Port = 70000 }, RouteInvalid},
		"a negative port":           {func(r *stackarchive.Route) { r.Port = -1 }, RouteInvalid},
		"no port, an older archive": {func(r *stackarchive.Route) { r.Port, r.Cert = 0, "" }, RouteNoPort},
		"no port and a bad domain":  {func(r *stackarchive.Route) { r.Port, r.Cert, r.Domain = 0, "", "a b" }, RouteInvalid},
	} {
		a := shopRoute()
		tc.change(&a)
		p := portsPreview(t, []stackarchive.Route{a}, nil).AddHost(openHost())
		r := p.Routes[0]
		if r.State != StateNotPossible || r.Code != tc.code || r.Fix == "" || p.Setup()[0].Action != nil || len(p.Blocks) != 0 {
			t.Errorf("%s: %+v", name, r)
		}
		if tc.code == RouteNoPort != strings.Contains(r.Command, "stack shop web <port>") || tc.code != RouteNoPort && r.Command != "" {
			t.Errorf("%s: the way by hand is %q", name, r.Command)
		}
	}
	p := portsPreview(t, []stackarchive.Route{shopRoute(), {Domain: "SHOP.example.test", Service: "web", Port: 81, Cert: "acme"}}, nil).AddHost(openHost())
	if p.Routes[0].State != StateSetUp || p.Routes[1].State != StateConflict {
		t.Errorf("a domain twice: %+v", p.Routes)
	}
}

func TestEveryStateOfAPort(t *testing.T) {
	web := stackarchive.Port{Service: "web", Port: 8080, Open: true, Reason: "demo shop"}
	for name, tc := range map[string]struct {
		port           stackarchive.Port
		h              Host
		code, reason   string
		state, command string
	}{
		"free":                   {web, openHost(), "", "demo shop", StateSetUp, "'demo shop' --confirm"},
		"in a range":             {stackarchive.Port{Service: "web", Port: 9001, Open: true, Reason: "x"}, openHost(), "", "x", StateSetUp, "firewall.open 9001 tcp x"},
		"open already":           {web, Host{Open: []hostfirewall.OpenPort{{Port: 8080, Protocol: "tcp", Reason: "mine"}}}, PortThere, "demo shop", StateThere, ""},
		"open for udp":           {web, Host{Open: []hostfirewall.OpenPort{{Port: 8080, Protocol: "udp"}}}, "", "demo shop", StateSetUp, "firewall.open"},
		"no firewall":            {web, Host{Firewall: errors.New("ufw is not turned on")}, PortNoFirewall, "demo shop", StateNotPossible, "firewall.open"},
		"not readable":           {web, Host{OpenErr: errors.New("permission denied")}, PortUnreadable, "demo shop", StateUnchecked, "firewall.open"},
		"closed on the old host": {stackarchive.Port{Service: "web", Port: 8080}, openHost(), PortClosed, "", StateClosed, ""},
		"closed and not known":   {stackarchive.Port{Service: "web", Port: 22}, openHost(), PortClosed, "", StateClosed, ""},
		"no reason":              {stackarchive.Port{Service: "web", Port: 8080, Open: true}, openHost(), "", "stack shop", StateSetUp, "'stack shop'"},
		"a reason of two lines":  {stackarchive.Port{Service: "web", Port: 8080, Open: true, Reason: "a\nb"}, openHost(), "", "stack shop", StateSetUp, "'stack shop'"},
		"a reason as an option":  {stackarchive.Port{Service: "web", Port: 8080, Open: true, Reason: "--force"}, openHost(), "", "stack shop", StateSetUp, "'stack shop'"},
		"the port of SSH":        {stackarchive.Port{Service: "web", Port: 22, Open: true, Reason: "x"}, openHost(), PortNotPublished, "", StateNotPossible, ""},
		"a port on loopback":     {stackarchive.Port{Service: "db", Port: 5432, Open: true, Reason: "x"}, openHost(), PortNotPublished, "", StateNotPossible, ""},
		"a port of udp":          {stackarchive.Port{Service: "web", Port: 5353, Open: true, Reason: "x"}, openHost(), PortNotPublished, "", StateNotPossible, ""},
	} {
		p := portsPreview(t, nil, []stackarchive.Port{tc.port}).AddHost(tc.h)
		x := p.Ports[0]
		if x.State != tc.state || x.Code != tc.code || x.Reason != tc.reason || !strings.Contains(x.Command, tc.command) || tc.command == "" && x.Command != "" || len(p.Blocks) != 0 {
			t.Errorf("%s: %+v", name, x)
		}
		var want []string
		if tc.state == StateSetUp || tc.state == StateUnchecked {
			want = []string{hostchange.ActionFirewallOpen, strconv.Itoa(tc.port.Port), "tcp", tc.reason}
		}
		if setup := p.Setup(); (len(setup) == 0) != (tc.state == StateClosed) || len(setup) > 0 && !slices.Equal(setup[0].Action, want) {
			t.Errorf("%s: setup %+v", name, setup)
		}
	}
}

func TestAnOldHostWithoutAListOfPortsIsNotTakenForAClosedOne(t *testing.T) {
	m := testManifest()
	m.Ports = []stackarchive.Port{{Service: "web", Port: 8080}, {Service: "db", Port: 8080}}
	m.NotChecked = []stackarchive.Issue{{Code: control.StackMoveFirewall}}
	p := previewOf(t, m, content("services:\n  web:\n    image: x\n    ports: [\"8080:80\"]\n"))
	if len(p.Ports) != 1 || p.Ports[0].Code != PortUnknown || !strings.Contains(p.Ports[0].Command, "8080") {
		t.Errorf("ports = %+v", p.Ports)
	}
}

func TestAPortOfASecretIsNotCertain(t *testing.T) {
	m := testManifest()
	m.Ports = []stackarchive.Port{{Service: "web", Port: 8080, Open: true}}
	p := previewOf(t, m, content("services:\n  web:\n    image: x\n    ports: [\"${WEB_PORT}:80\"]\n",
		item{name: "stack/.env", data: "WEB_PORT=8080\n"}, item{name: "stack/secrets.env", data: "WEB_PORT=22\n"}))
	if p.Ports[0].Code != PortNotPublished || !slices.ContainsFunc(p.NotChecked, func(n control.StackMoveUnchecked) bool { return n.What == "ports" }) {
		t.Errorf("ports = %+v, not checked %+v", p.Ports, p.NotChecked)
	}
}

func TestATakenPortBlocksTheImport(t *testing.T) {
	for name, tc := range map[string]struct {
		l    firewall.Port
		want string
	}{
		"a socket":                  {firewall.Port{Protocol: "tcp", Address: "0.0.0.0", Port: 8080}, "web: port 8080/tcp"},
		"a container":               {firewall.Port{Protocol: "tcp", Address: "0.0.0.0", Port: 9002, Container: "blog-app-1"}, "web: port 9002/tcp (blog-app-1)"},
		"loopback on loopback":      {firewall.Port{Protocol: "tcp", Address: "127.0.0.1", Port: 5432}, "db: port 5432/tcp"},
		"all addresses on loopback": {firewall.Port{Protocol: "tcp", Address: "::", Port: 5432}, "db: port 5432/tcp"},
		"another address":           {firewall.Port{Protocol: "tcp", Address: "192.0.2.1", Port: 5432}, ""},
		"IPv6 only":                 {firewall.Port{Protocol: "tcp", Address: "::1", Port: 5432}, ""},
		"another protocol":          {firewall.Port{Protocol: "tcp", Address: "0.0.0.0", Port: 5353}, ""},
		"udp":                       {firewall.Port{Protocol: "udp", Address: "127.0.0.53", Port: 5353}, "web: port 5353/udp"},
	} {
		p := portsPreview(t, nil, nil).AddHost(Host{Listening: []firewall.Port{tc.l}})
		if tc.want == "" {
			if len(p.Blocks) != 0 {
				t.Errorf("%s: %+v", name, p.Blocks)
			}
			continue
		}
		if !slices.Equal(codes(p), []string{BlockPortTaken}) || !slices.Equal(p.Blocks[0].Items, []string{tc.want}) {
			t.Errorf("%s: %+v", name, p.Blocks)
		}
	}
}

func TestDNSIsLookedUpForACertificateOnly(t *testing.T) {
	inner := shopRoute()
	inner.Domain, inner.Cert = "inner.example.test", "internal"
	p := portsPreview(t, []stackarchive.Route{shopRoute(), inner}, nil)
	for state, addrs := range map[netshow.DNSState][]netip.Addr{netshow.DNSHere: {netip.MustParseAddr("192.0.2.1")}, netshow.DNSElsewhere: {netip.MustParseAddr("192.0.2.9")}, netshow.DNSNone: nil, netshow.DNSFailed: nil} {
		got := p.AddHost(openHost()).AddDNS([]netshow.NameCheck{{Name: shopDomain, State: state, Addrs: addrs}, {Name: inner.Domain, State: state}})
		if r := got.Routes[0]; r.DNS != state || len(r.Addresses) != len(addrs) || r.State != StateSetUp || got.Routes[1].DNS != "" {
			t.Errorf("%s: %+v", state, got.Routes)
		}
	}
	if !p.AddHost(Host{}).Routes[0].LooksUpDNS() || p.AddHost(openHost()).Routes[1].LooksUpDNS() {
		t.Error("the wrong domains are looked up")
	}
}
