package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// labelHost is a fake of what the search for labels reads.
type labelHost struct {
	details []control.ContainerDetail
	// stacksErr leaves a note about a part that could not be read and changes no state.
	stacksErr error
}

func (h labelHost) Stacks(context.Context) ([]control.StacksResult, error) { return nil, h.stacksErr }

func (h labelHost) Containers(context.Context) ([]control.ContainerGroup, error) {
	g := control.ContainerGroup{Engine: control.EngineSystem}
	for _, d := range h.details {
		g.Containers = append(g.Containers, control.ContainerSummary{Name: d.Name, EngineState: "running"})
	}
	return []control.ContainerGroup{g}, nil
}

func (h labelHost) Container(_ context.Context, name string) (control.ContainerDetail, error) {
	i := slices.IndexFunc(h.details, func(d control.ContainerDetail) bool { return d.Name == name })
	return h.details[i], nil
}

// ownTraefik installs the Traefik of the recipe with its files for the routes below recipe.StackRoot.
func ownTraefik(t *testing.T, labels string, list []routes.Route) control.ContainerDetail {
	t.Helper()
	rec, _ := recipes.Default().Get(recipe.TraefikRecipeName)
	files, err := rec.Files("apt", map[string]string{"acme-email": "", recipe.StackLabels: labels})
	if err != nil {
		t.Fatal(err)
	}
	dir := recipe.StackDir(recipe.TraefikRecipeName)
	past := time.Now().Add(-time.Hour)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		file := filepath.Join(dir, filepath.Base(f.Path))
		if err := os.WriteFile(file, f.Content, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, past, past); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := routes.TraefikBesideLabels.Sync(filepath.Join(dir, "dynamic"), routes.List{Routes: list}, routes.ProxyGateway); err != nil {
		t.Fatal(err)
	}
	d := control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: "traefik-traefik-1", Image: "traefik:3.8.1", UptimeSeconds: 60},
		Project: "traefik", Engine: control.EngineSystem,
		Mounts: []control.ContainerMount{{Source: routes.LabelsSocketDir, Destination: routes.LabelsSocketDir}},
		Labels: map[string]string{"com.docker.compose.service": "traefik", "com.docker.compose.project.working_dir": dir}}
	for _, stack := range []string{"blog", "wiki", "legacy", "files"} {
		d.Networks = append(d.Networks, control.ContainerNetwork{Name: routes.NetworkName(stack)})
	}
	return d
}

// labelled is the container of an invented stack with its labels and ports; extra are label keys and values.
func labelled(stack, domain string, ports []int, extra ...string) control.ContainerDetail {
	d := control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: stack + "-web-1", Image: "example/web:1"}, Project: stack,
		Engine: control.EngineSystem, Networks: []control.ContainerNetwork{{Name: routes.NetworkName(stack)}},
		Labels: map[string]string{"com.docker.compose.project": stack, "com.docker.compose.service": "web", "traefik.enable": "true",
			"traefik.docker.network": routes.NetworkName(stack), "traefik.http.routers." + stack + ".rule": "Host(`" + domain + "`)"}}
	for _, p := range ports {
		d.Ports = append(d.Ports, control.ContainerPort{PrivatePort: p})
	}
	for i := 0; i+1 < len(extra); i += 2 {
		if extra[i+1] == "" {
			delete(d.Labels, extra[i])
			continue
		}
		d.Labels[extra[i]] = extra[i+1]
	}
	return d
}

var demoRootMu sync.Mutex

// demoRoutes are two invented routes and labels in every state: blog replaces a route, wiki is active, legacy lacks
// traefik.enable and files exposes several ports.
func demoRoutes(t *testing.T) routeRead {
	t.Helper()
	// The screens of the check open side by side, and the folder of the stacks is one for all of them.
	demoRootMu.Lock()
	defer demoRootMu.Unlock()
	old := recipe.StackRoot
	recipe.StackRoot = t.TempDir()
	defer func() { recipe.StackRoot = old }()
	list := []routes.Route{
		{Domain: "app.example.org", Cert: routes.CertInternal, Target: routes.Target{Kind: routes.KindStack, Stack: "shop", Service: "web", Port: 8080}},
		{Domain: "blog.example.org", Cert: routes.CertACME, Target: routes.Target{Kind: routes.KindStack, Stack: "blog", Service: "web", Port: 80}},
	}
	host := labelHost{stacksErr: errors.New("no answer"), details: []control.ContainerDetail{
		ownTraefik(t, "on", list),
		labelled("blog", "blog.example.org", []int{80}),
		labelled("wiki", "wiki.example.org", []int{3000}),
		labelled("legacy", "legacy.example.org", []int{9000}, "traefik.enable", ""),
		labelled("files", "files.example.org", []int{80, 443}),
	}}
	return routeRead{routes: list, labels: routefound.Collect(context.Background(), host)}
}

// markLabels marks the row of the labels for the domain.
func markLabels(t *testing.T, m *Model, domain string) {
	t.Helper()
	i := slices.IndexFunc(m.sw.rt.rows, func(r routeRow) bool { return r.found != nil && r.domain == domain })
	if i < 0 || !m.sw.rt.list.Select(m.sw.rt.rows[i].id) {
		t.Fatalf("no labels for %s in the list", domain)
	}
}

func routesModel(t *testing.T, lang i18n.Lang, width, height int) (*Model, *fakeRoot) {
	t.Helper()
	m, f := softwareModel(t, lang, width, height)
	if err := hostchange.RegisterRouteActions(m.hostReg); err != nil {
		t.Fatal(err)
	}
	data := demoRoutes(t)
	m.sw.rt.src = func(context.Context) (routeRead, error) { return data, nil }
	send(m, "tab:software/routes")
	return m, f
}

func TestRoutesListsOwnRoutesAndThoseFromLabelsWithTheirState(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"Recipes", "Routes", "STATE", "app.example.org", "service web of stack shop, port 8080", "made by the proxy", "Let's Encrypt",
			"wiki.example.org", "labels of wiki/web", "active", "not active", "cannot check", "replaced", "could not be read", "add route", "remove route",
			"Qatlas Host leaves them alone"},
		i18n.German: {"Rezepte", "Routen", "STAND", "Dienst web von Stack shop, Port 8080", "vom Proxy erzeugt", "Labels von legacy/web", "nicht aktiv",
			"nicht prüfbar", "ersetzt", "Route anlegen"},
	} {
		m, _ := routesModel(t, lang, wideWidth, 40)
		contains(t, m, want...)
	}
}

func TestRoutesSaysWhyAndWhatTheMarkedRowOffers(t *testing.T) {
	m, _ := routesModel(t, i18n.English, wideWidth, 40)
	offered := func() bool { _, ok := m.routeInstead(); return ok }
	for domain, want := range map[string]struct {
		text  []string
		offer bool
	}{
		"wiki.example.org":   {[]string{"Labels of wiki/web. Found in: running container wiki-web-1", "Traefik sends the requests"}, false},
		"legacy.example.org": {[]string{"the label traefik.enable=true is missing", "add a route in Qatlas Host instead", "route instead"}, true},
		"files.example.org":  {[]string{"Traefik takes the lowest, 80"}, true},
		"blog.example.org":   {[]string{"Labels of blog/web"}, false},
	} {
		markLabels(t, m, domain)
		contains(t, m, want.text...)
		if offered() != want.offer {
			t.Errorf("%s: offer %v", domain, !want.offer)
		}
	}
	m.sw.rt.list.Select("blog.example.org")
	contains(t, m, "The labels of blog/web serve the domain. The route has no effect and can be removed.", "remove route")
}

func TestRoutesOffersARouteInPlaceOfLabelsThatDoNotWork(t *testing.T) {
	m, f := routesModel(t, i18n.English, wideWidth, 40)
	send(m, "down")
	markLabels(t, m, "legacy.example.org")
	send(m, "enter")
	contains(t, m, "Add a route", "legacy.example.org", "legacy", "9000")
	send(m, "ctrl+s")
	contains(t, m, "Send the requests for legacy.example.org")
	send(m, "y")
	requestWith(t, f, "host", "apply", "--confirm", "--output", "json", "--", hostchange.ActionRouteAdd, "legacy.example.org", routes.CertACME,
		routes.KindStack, "legacy", "web", "9000")
}

func TestRoutesNamesTheLabelsThatServeTheDomainOfANewRoute(t *testing.T) {
	m, _ := routesModel(t, i18n.English, wideWidth, 40)
	send(m, "n")
	send(m, seq(typed("wiki.example.org"), keys("tab", "tab"), typed("shop"), keys("tab"), typed("api"), keys("tab"), typed("3000"), keys("ctrl+s"))...)
	if screen := flat(m.render()); !strings.Contains(screen, "labels of wiki/web already serve") {
		t.Errorf("the question lacks the labels:\n%s", screen)
	}
}

func TestRoutesNamesTheDomainsThatStopWithCaddy(t *testing.T) {
	data := demoRoutes(t)
	for lang, want := range map[i18n.Lang][2]string{i18n.English: {"stop working: wiki.example.org.", "no answer"},
		i18n.German: {"nicht mehr: wiki.example.org.", "keine Antwort"}} {
		m, _ := routesModel(t, lang, wideWidth, 40)
		var got []string
		for _, l := range m.caddyWarning(data) {
			got = append(got, l.Text)
		}
		if text := strings.Join(got, " "); !strings.Contains(text, want[0]) || !strings.Contains(text, "files.example.org") ||
			!strings.Contains(text, want[1]) || strings.Contains(text, "blog.example.org") {
			t.Errorf("%s: %q", lang, text)
		}
	}
}

func TestRoutesReadsTheLabelsBeforeAProposedSwitchToCaddy(t *testing.T) {
	m, _ := softwareModel(t, i18n.English, wideWidth, 40)
	data := demoRoutes(t)
	m.sw.rt.src = func(context.Context) (routeRead, error) { return data, nil }
	d := hostProposalDetail{change: control.ProposalHostChange{Action: hostchange.ActionProxySwitch, Args: []string{recipe.CaddyRecipeName}}}
	cmd := m.readLabelsFor(d)
	if cmd == nil || m.sw.rt.read {
		t.Fatal("the switch does not read the labels by itself")
	}
	if msg, ok := cmd().(proposalLabelsMsg); !ok || len(msg.data.labels.Found) == 0 {
		t.Fatalf("no labels: %v", msg)
	}
	d.change.Args = []string{recipe.TraefikRecipeName}
	if m.readLabelsFor(d) != nil {
		t.Error("a switch to Traefik reads labels")
	}
}

func TestEveryReasonOfLabelsHasATextInBothLanguages(t *testing.T) {
	english, german := routesEnglish(), routesGerman()
	for _, c := range routefound.Codes() {
		en, de := english[reasonID(c)], german[reasonID(c)]
		places := strings.Count(routefound.Template(c), "%s")
		for _, s := range []string{en, de} {
			if s == "" || strings.Count(s, "%s") != places || strings.Contains(s, ";") || strings.Contains(s, "qhost") {
				t.Errorf("%s: %q", c, s)
			}
		}
	}
}

func TestRoutesAddsARouteThroughTheFormAndHostApply(t *testing.T) {
	m, f := routesModel(t, i18n.English, wideWidth, 40)
	send(m, "n")
	contains(t, m, "Add a route", "Domain", "Stack", "Service", "Port", "Certificate")
	send(m, seq(typed("new.example.org"), keys("tab", "tab"), typed("shop"), keys("tab"), typed("api"), keys("tab"), typed("3000"), keys("ctrl+s"))...)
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
	send(m, seq(typed("admin.example.org"), keys("tab", "pick:next", "tab", "tab", "tab"), typed("9000"), keys("ctrl+s"))...)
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
	send(m, seq(typed("x.example.org"), keys("tab", "tab"), typed("shop"), keys("tab"), typed("web"), keys("tab"), typed("0"), keys("ctrl+s"))...)
	contains(t, m, "Enter a port number from 1 to 65535")
	if m.set.form == nil || len(f.reqs) != 0 {
		t.Fatalf("a refused form ran %v", f.reqs)
	}
	m, f = routesModel(t, i18n.English, wideWidth, 40)
	send(m, "n")
	send(m, seq(typed("*.example.org"), keys("tab", "tab"), typed("shop"), keys("tab"), typed("web"), keys("tab"), typed("80"), keys("ctrl+s"))...)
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
	m, _ := softwareModel(t, i18n.English, wideWidth, 40)
	data := demoRoutes(t)
	m.sw.rt.src = func(context.Context) (routeRead, error) { return routeRead{labels: data.labels}, nil }
	send(m, "tab:software/routes")
	contains(t, m, "labels of wiki/web", "active")
	for _, h := range m.routeHints() {
		if h.Action == actRemove {
			t.Error("remove is offered without a route")
		}
	}
}

func TestGoldenRoutes(t *testing.T) {
	for name, keysPressed := range map[string][]string{"list": nil, "detail": keys("down", "down", "down", "down", "down"), "form": keys("n")} {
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
