package stackmove

import (
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

func demoHost() Host {
	return Host{
		Routes: func() (routes.List, error) {
			return routes.List{Routes: []routes.Route{
				{Domain: "shop.example.test", Target: routes.Target{Kind: routes.KindStack, Stack: "shop", Service: "web", Port: 8080}, Cert: routes.CertACME},
				{Domain: "other.example.test", Target: routes.Target{Kind: routes.KindStack, Stack: "other", Service: "web"}},
				{Domain: "host.example.test", Target: routes.Target{Kind: routes.KindHost, Port: 9090}, Cert: routes.CertACME},
				{Domain: "more.example.test", Target: routes.Target{Kind: routes.KindHost, Port: 9091}},
			}}, nil
		},
		Firewall: func() (hostfirewall.PortsList, error) {
			return hostfirewall.PortsList{Exists: true, Ports: []hostfirewall.OpenPort{{Port: 8080, Protocol: "tcp", Reason: "shop"}}}, nil
		},
		Hooks: func() ([]hookservice.Hook, error) {
			return []hookservice.Hook{
				{ID: "h-00000001", Stack: "shop", Instance: "system"}, {ID: "h-00000002", Stack: "shop", Instance: "alice"},
				{ID: "h-00000003", Stack: "other", Instance: "system"},
			}, nil
		},
	}
}

func demoResult() control.StackMoveCheckResult {
	return control.StackMoveCheckResult{Stack: "shop", Engine: control.EngineSystem, Ports: []control.StackMovePort{
		{Service: "web", Port: 8080}, {Service: "web", Port: 9090},
	}}
}

func TestAddListsRoutesPortsAndWebhooksOfTheStack(t *testing.T) {
	res := demoHost().Add(demoResult())
	if !slices.Equal(res.Routes, []control.StackMoveRoute{{Domain: "shop.example.test", Service: "web", Port: 8080, Cert: "acme"}}) {
		t.Fatalf("routes = %+v", res.Routes)
	}
	if !res.Ports[0].Open || res.Ports[0].Reason != "shop" || res.Ports[1].Open {
		t.Fatalf("ports = %+v", res.Ports)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Code != control.StackMoveWebhook || !slices.Equal(res.Warnings[0].Items, []string{"h-00000001"}) {
		t.Fatalf("warnings = %+v", res.Warnings)
	}
	if len(res.NotChecked) != 0 {
		t.Fatalf("not checked = %+v", res.NotChecked)
	}
}

func TestAddNamesWhatItCouldNotRead(t *testing.T) {
	h := demoHost()
	fail := errors.New("denied")
	h.Routes = func() (routes.List, error) { return routes.List{}, fail }
	h.Firewall = func() (hostfirewall.PortsList, error) { return hostfirewall.PortsList{}, nil }
	h.Hooks = func() ([]hookservice.Hook, error) { return nil, fail }
	res := h.Add(demoResult())
	var what []string
	for _, n := range res.NotChecked {
		what = append(what, n.What)
	}
	if !slices.Equal(what, []string{"routes", "firewall", "webhook"}) || len(res.Warnings) != 0 || len(res.Routes) != 0 {
		t.Fatalf("res = %+v", res)
	}
}

func TestAddMatchesTheInstanceOfARootlessEngine(t *testing.T) {
	r := demoResult()
	r.Engine = "rootless:alice"
	res := demoHost().Add(r)
	if len(res.Warnings) != 1 || !slices.Equal(res.Warnings[0].Items, []string{"h-00000002"}) {
		t.Fatalf("warnings = %+v", res.Warnings)
	}
	if !slices.Equal(res.Routes, []control.StackMoveRoute{{Domain: "host.example.test", Service: "web", Port: 9090, Cert: "acme"}}) {
		t.Fatalf("routes = %+v", res.Routes)
	}
}
