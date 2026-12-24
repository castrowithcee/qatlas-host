package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// labelsSource is a host with the Traefik of qhost and the stack demo, whose service has the rules given.
type labelsSource struct{ rules map[string]string }

func (labelsSource) Stacks(context.Context) ([]control.StacksResult, error) { return nil, nil }
func (labelsSource) Containers(context.Context) ([]control.ContainerGroup, error) {
	return []control.ContainerGroup{{Containers: []control.ContainerSummary{{Name: "demo-web-1", EngineState: "running"}, {Name: "traefik-traefik-1", EngineState: "running"}}}}, nil
}
func (s labelsSource) Container(_ context.Context, name string) (control.ContainerDetail, error) {
	net := routes.NetworkName("demo")
	d := control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: name, Image: "traefik:3.8.1"}, Project: "traefik", Engine: control.EngineSystem,
		Networks: []control.ContainerNetwork{{Name: net}}, Mounts: []control.ContainerMount{{Destination: routes.LabelsSocketDir}},
		Labels: map[string]string{"com.docker.compose.service": "traefik", "com.docker.compose.project.working_dir": recipe.StackDir("traefik")}}
	if name != "demo-web-1" {
		return d, nil
	}
	d.Image, d.Project, d.Mounts, d.Ports = "example/web:1", "demo", nil, []control.ContainerPort{{PrivatePort: 80}}
	d.Labels = map[string]string{"com.docker.compose.project": "demo", "com.docker.compose.service": "web", "traefik.enable": "true", "traefik.docker.network": net}
	for router, rule := range s.rules {
		d.Labels["traefik.http.routers."+router+".rule"] = rule
	}
	return d, nil
}

// useLabels sets up that host; the routes of qhost are those of the list.
func useLabels(t *testing.T, list string, rules map[string]string) {
	t.Helper()
	oldRoot, oldSource := recipe.StackRoot, routeFoundSource
	recipe.StackRoot = t.TempDir()
	routeFoundSource = func(*cobra.Command, *notRunning) routefound.Source { return labelsSource{rules} }
	t.Cleanup(func() { recipe.StackRoot, routeFoundSource = oldRoot, oldSource })
	useRouteList(t, list)
	dir := recipe.StackDir("traefik")
	l, err := routes.Decode([]byte(list))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := routes.TraefikBesideLabels.Sync(filepath.Join(dir, "dynamic"), l, routes.ProxyGateway); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"compose.yaml": "services: {}\n", "traefik.yml": "entryPoints:\n  websecure:\n    address: ':443'\n    http:\n      tls:\n        certResolver: letsencrypt\n" +
		"providers:\n  docker:\n    endpoint: " + routes.LabelsEndpoint + "\n    exposedByDefault: false\ncertificatesResolvers:\n  letsencrypt:\n    acme:\n      storage: x\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The configuration is as old as it can be, so that the container started after it.
	if err := os.Chtimes(filepath.Join(dir, "traefik.yml"), time.Unix(0, 0), time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
}

func TestRouteListShowsTheStateOfLabelsAndOfRoutesTheyReplace(t *testing.T) {
	useHostFixture(t, 1000)
	useLabels(t, demoRoutes, map[string]string{"old": "Host(`old.example.org`) || Host(`a.example.org`)", "bad": "Host(`bad.example.org`) &&"})
	code, out, errOut := run(t, "route", "list")
	if code != 0 || !strings.Contains(out, "Found labels") || !strings.Contains(out, "Host(`old.example.org`)") ||
		!strings.Contains(out, "never changes") || !strings.Contains(out, "running container demo-web-1") || !strings.Contains(out, "the route can be removed") ||
		!strings.Contains(out, "a form that Traefik refuses") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	_, out, _ = run(t, "route", "list", "--output", "json")
	var rows []struct{ Domain, Kind, Stack, State, Reason, Note, Router, Container, Proxy string }
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, strings.Join([]string{r.Kind, r.Domain, r.State, r.Reason, r.Proxy}, " "))
	}
	want := "host a.example.org replaced  |stack b.example.org   |label bad.example.org inactive rule-invalid traefik-traefik-1|" +
		"label a.example.org active  traefik-traefik-1|label old.example.org active  traefik-traefik-1"
	if strings.Join(got, "|") != want {
		t.Errorf("%s", strings.Join(got, "|"))
	}
	sameAsCommand(t, "route.list", `{}`, "route", "list")
}

func TestRouteAddNamesLabelsThatServeTheDomain(t *testing.T) {
	newChangeFixture(t, 0)
	if err := hostchange.RegisterRouteActions(changeEnv.registry()); err != nil {
		t.Fatal(err)
	}
	useLabels(t, "", map[string]string{"old": "Host(`old.example.org`)", "part": "Host(`part.example.org`) && PathPrefix(`/api`)"})
	for domain, want := range map[string]string{"old.example.org": "already serve old.example.org and go before a route", "part.example.org": "by the rule Host(`part.example.org`) &&", "new.example.org": ""} {
		code, _, errOut := run(t, "route", "add", domain, "host", "3000")
		if code != 2 || want != "" && !strings.Contains(errOut, want) || want == "" && strings.Contains(errOut, "Traefik labels of") {
			t.Errorf("%s: code %d, stderr %q", domain, code, errOut)
		}
	}
}

func TestTheNoteOfASwitchToCaddyNamesDomainsThatOnlyLabelsHave(t *testing.T) {
	useLabels(t, demoRoutes, map[string]string{"old": "Host(`old.example.org`)", "a": "Host(`a.example.org`)", "auth": "Host(`auth.example.org`)"})
	note := func(action ...string) string {
		var out strings.Builder
		c := quietCommand(context.Background())
		c.SetErr(&out)
		showLabelNote(c, action)
		return out.String()
	}
	if got := note(hostchange.ActionProxySwitch, "caddy"); !strings.Contains(got, "stop working: auth.example.org, old.example.org.") || strings.Contains(got, "a.example.org, ") {
		t.Errorf("%q", got)
	}
	for _, action := range [][]string{{hostchange.ActionProxySwitch, "traefik"}, {hostchange.ActionRouteRemove, "old.example.org"}, {hostchange.ActionProxySwitch}} {
		if got := note(action...); got != "" {
			t.Errorf("%v: %q", action, got)
		}
	}
}
