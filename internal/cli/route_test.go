package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
)

const demoRoutes = `{"version":1,"routes":[
{"domain":"b.example.org","cert":"internal","target":{"kind":"stack","stack":"blog","service":"web","port":80}},
{"domain":"a.example.org","cert":"acme","target":{"kind":"host","port":3000}}]}`

func useRouteList(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "routes.json")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := routeListFile
	routeListFile = func() string { return path }
	t.Cleanup(func() { routeListFile = old })
}

func TestRouteListShowsTheRoutesSortedAndNothingWithoutAList(t *testing.T) {
	useHostFixture(t, 1000)
	useRouteList(t, demoRoutes)
	code, out, errOut := run(t, "route", "list", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	a, b := strings.Index(out, "a.example.org"), strings.Index(out, "b.example.org")
	if a < 0 || b < a || !strings.Contains(out, `"service": "web"`) && !strings.Contains(out, `"service":"web"`) {
		t.Fatalf("stdout %s", out)
	}
	useRouteList(t, "")
	if code, out, errOut := run(t, "route", "list"); code != 0 || strings.Contains(out, "example") {
		t.Fatalf("empty: code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestRouteListRefusesADamagedListAndNonAdministrators(t *testing.T) {
	useHostFixture(t, 1000)
	useRouteList(t, `{"version":1,"routes":[{"domain":"x"}]}`)
	if code, _, _ := run(t, "route", "list"); code == 0 {
		t.Error("a damaged list was shown")
	}
	useHostFixture(t, 1001)
	if code, _, errOut := run(t, "route", "list"); code != 1 || !strings.Contains(errOut, "reserved for administrators") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestRouteAddAsksFirstAndNeedsRoot(t *testing.T) {
	f := newChangeFixture(t, 0)
	if err := hostchange.RegisterRouteActions(changeEnv.registry()); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run(t, "route", "add", "app.example.org", "stack", "shop", "web", "8080")
	if code != 2 || !strings.Contains(errOut, "qhost-proxy-shop") || !strings.Contains(errOut, "app.example.org") || len(f.w.calls) != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if code, _, _ := run(t, "route", "add", "*.example.org", "host", "80", "--confirm"); code == 0 {
		t.Error("a wildcard was accepted")
	}
	if code, _, _ := run(t, "route", "add", "app.example.org", "stack", "shop", "web", "8080", "--cert", "none", "--confirm"); code == 0 {
		t.Error("an unknown certificate was accepted")
	}
	newChangeFixture(t, 1000)
	if code, _, errOut := run(t, "route", "remove", "app.example.org", "--confirm"); code != 1 || !strings.Contains(errOut, "sudo") {
		t.Fatalf("not root: code %d, stderr %q", code, errOut)
	}
}

func TestTheStateOfAJoinInTheComposeFilesIsTheOneTheActionRefuses(t *testing.T) {
	if hostchange.JoinHeldInCompose != control.NetworkStateCompose {
		t.Fatalf("%q != %q", hostchange.JoinHeldInCompose, control.NetworkStateCompose)
	}
}

func TestRouteListCallAnswersWhatTheCommandPrints(t *testing.T) {
	useHostFixture(t, 0)
	useRouteList(t, demoRoutes)
	sameAsCommand(t, "route.list", `{}`, "route", "list")
}

type labelsSource struct{}

func (labelsSource) Stacks(context.Context) ([]control.StacksResult, error) { return nil, nil }
func (labelsSource) Containers(context.Context) ([]control.ContainerGroup, error) {
	return []control.ContainerGroup{{Containers: []control.ContainerSummary{{Name: "demo-web-1", EngineState: "running"}}}}, nil
}
func (labelsSource) Container(context.Context, string) (control.ContainerDetail, error) {
	return control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: "demo-web-1"}, Project: "demo", Labels: map[string]string{"com.docker.compose.service": "web",
		"traefik.enable": "true", "traefik.http.routers.web.rule": "Host(`old.example.org`)"}}, nil
}

func TestRouteListTableShowsFoundLabelsAndJSONStaysTheRoutes(t *testing.T) {
	useHostFixture(t, 1000)
	useRouteList(t, demoRoutes)
	old := routeFoundSource
	routeFoundSource = func(*cobra.Command, *notRunning) routefound.Source { return labelsSource{} }
	t.Cleanup(func() { routeFoundSource = old })
	code, out, errOut := run(t, "route", "list")
	if code != 0 || !strings.Contains(out, "Found labels") || !strings.Contains(out, "Host(`old.example.org`)") ||
		!strings.Contains(out, "never changes") || !strings.Contains(out, "running container demo-web-1") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, out, _ := run(t, "route", "list", "--output", "json"); strings.Contains(out, "old.example.org") {
		t.Errorf("json holds found labels: %s", out)
	}
}
