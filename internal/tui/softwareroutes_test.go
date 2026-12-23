package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// demoRoutes are two invented routes and two labels found: one in a compose file and a running container, one in a
// container only.
func demoRoutes() routeRead {
	return routeRead{
		routes: []routes.Route{
			{Domain: "app.example.org", Cert: routes.CertInternal, Target: routes.Target{Kind: routes.KindStack, Stack: "shop", Service: "web", Port: 8080}},
			{Domain: "blog.example.org", Cert: routes.CertACME, Target: routes.Target{Kind: routes.KindStack, Stack: "blog", Service: "web", Port: 80}},
		},
		found: []routefound.Found{
			{Stack: "wiki", Service: "web", Container: "wiki-web-1", Router: "wiki", Rule: "Host(`wiki.example.org`)", Enable: "true", InCompose: true, Running: true},
			{Stack: "legacy", Service: "app", Container: "legacy-app-1", Enable: "true", Running: true},
		},
		notes: []string{"the labels of container odd-1 could not be read: no such container"},
	}
}

func routesModel(t *testing.T, lang i18n.Lang, width, height int) (*Model, *fakeRoot) {
	t.Helper()
	m, f := softwareModel(t, lang, width, height)
	if err := hostchange.RegisterRouteActions(m.hostReg); err != nil {
		t.Fatal(err)
	}
	m.sw.rt.src = func(context.Context) (routeRead, error) { return demoRoutes(), nil }
	send(m, "tab:software/routes")
	return m, f
}

func TestRoutesListsTheRoutesAndTheLabelsFoundAndSaysTheyStayAsTheyAre(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"Recipes", "Routes", "DOMAIN", "app.example.org", "service web of stack shop, port 8080", "made by the proxy", "Let's Encrypt",
			"Found labels", "leaves them alone", "wiki/web: Host(`wiki.example.org`)", "compose file and running container wiki-web-1",
			"legacy/app: traefik.enable=true, no rule", "could not be read", "add route", "remove route"},
		i18n.German: {"Rezepte", "Routen", "Dienst web von Stack shop, Port 8080", "vom Proxy erzeugt", "Gefundene Labels", "lässt sie in Ruhe",
			"laufender Container legacy-app-1", "Route anlegen"},
	} {
		m, _ := routesModel(t, lang, wideWidth, 40)
		contains(t, m, want...)
	}
}

func TestRoutesAddsARouteThroughTheFormAndHostApply(t *testing.T) {
	m, f := routesModel(t, i18n.English, wideWidth, 40)
	send(m, "n")
	contains(t, m, "Add a route", "Domain", "Stack", "Service", "Port", "Certificate")
	send(m, seq(typed("new.example.org"), keys("tab", "tab"), typed("shop"), keys("tab"), typed("api"), keys("tab"), typed("3000"), keys("f2"))...)
	screen := flat(m.render())
	for _, want := range []string{"Send the requests for new.example.org", "stack shop, port 3000?", "qhost-proxy-shop",
		"next rollout", "Nothing in your compose files or the firewall changes"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRouteAdd, "new.example.org", routes.CertACME,
		routes.KindStack, "shop", "api", "3000")
}

func TestRoutesAddsARouteToThePortOnTheHost(t *testing.T) {
	m, f := routesModel(t, i18n.English, wideWidth, 40)
	send(m, "n")
	send(m, seq(typed("admin.example.org"), keys("tab", "right", "tab", "tab", "tab"), typed("9000"), keys("f2"))...)
	screen := flat(m.render())
	for _, want := range []string{"Send the requests for admin.example.org to port 9000", "10.213.42.1", "10.213.42.0/24 only",
		"reverse proxy route to <domain>"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRouteAdd, "admin.example.org", routes.CertACME,
		routes.KindHost, "9000")
}

func TestRoutesRefusesABadPortAndABadDomainInTheForm(t *testing.T) {
	m, f := routesModel(t, i18n.English, wideWidth, 40)
	send(m, "n")
	send(m, seq(typed("x.example.org"), keys("tab", "tab"), typed("shop"), keys("tab"), typed("web"), keys("tab"), typed("0"), keys("f2"))...)
	contains(t, m, "Enter a port number from 1 to 65535")
	if m.set.form == nil || len(f.reqs) != 0 {
		t.Fatalf("a refused form ran %v", f.reqs)
	}
	m, f = routesModel(t, i18n.English, wideWidth, 40)
	send(m, "n")
	send(m, seq(typed("*.example.org"), keys("tab", "tab"), typed("shop"), keys("tab"), typed("web"), keys("tab"), typed("80"), keys("f2"))...)
	if m.modal != nil || m.set.form == nil || len(f.reqs) != 0 {
		t.Fatalf("a wildcard domain went on:\n%s", m.render())
	}
	contains(t, m, "wildcard")
}

func TestRoutesRemovesTheMarkedRouteAfterAsking(t *testing.T) {
	m, f := routesModel(t, i18n.German, wideWidth, 40)
	if !m.sw.rt.list.Select("blog.example.org") {
		t.Fatal("route not in the list")
	}
	send(m, "d")
	contains(t, m, "Die Route für blog.example.org entfernen?", "verlässt der Proxy das Netz", "qhost-proxy-blog")
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRouteRemove, "blog.example.org")
}

func TestRoutesShowsTheReasonWhenTheyCannotBeRead(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, wideWidth, 30)
	m.sw.rt.src = func(context.Context) (routeRead, error) { return routeRead{}, errors.New("boom") }
	send(m, "tab:software/routes")
	contains(t, m, "The routes could not be read: boom")
}

func TestRoutesHasNoRemoveWithoutARoute(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, wideWidth, 30)
	m.sw.rt.src = func(context.Context) (routeRead, error) { return routeRead{found: demoRoutes().found}, nil }
	send(m, "tab:software/routes")
	contains(t, m, "No routes yet", "Found labels")
	for _, h := range m.routeHints() {
		if h.Action == actRemove {
			t.Error("remove is offered without a route")
		}
	}
}

func TestGoldenRoutes(t *testing.T) {
	for name, keysPressed := range map[string][]string{"list": nil, "form": keys("n")} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(name+"."+lname+"."+size, func(t *testing.T) {
					m, _ := routesModel(t, lang, dim[0], dim[1])
					send(m, keysPressed...)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "routes."+name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
