package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// importHost is the invented host an import is previewed on: no proxy, ufw with no open port, no socket, no DNS record.
type importHost struct {
	t          *testing.T
	fs         fstest.MapFS
	root       bool
	ufw        string
	containers []firewall.Container
	dns        netDNS
	ports      string
}

func useImportHost(t *testing.T) *importHost {
	t.Helper()
	dir := t.TempDir()
	h := &importHost{t: t, root: true, ufw: "active", dns: netDNS{}, ports: filepath.Join(dir, "firewall-ports.json"),
		fs: fstest.MapFS{"etc/ufw/ufw.conf": {Data: []byte("ENABLED=yes\n")}, "etc/ufw/user.rules": {}}}
	oldEnv, oldContainers, oldFirewall, oldList, oldPorts, oldNet, oldRoot := firewallEnv, firewallContainers, importFirewallHost, routeListFile, firewallPortsFile, netSources, recipe.StackRoot
	t.Cleanup(func() {
		firewallEnv, firewallContainers, importFirewallHost, routeListFile, firewallPortsFile, netSources, recipe.StackRoot = oldEnv, oldContainers, oldFirewall, oldList, oldPorts, oldNet, oldRoot
	})
	recipe.StackRoot, firewallPortsFile = filepath.Join(dir, "stacks"), h.ports
	routeListFile = func() string { return filepath.Join(dir, "routes.json") }
	firewallEnv = func() firewall.Env { return firewall.Env{FS: h.fs} }
	firewallContainers = func(context.Context) ([]firewall.Container, []firewall.Note) { return h.containers, nil }
	importFirewallHost = func() hostchange.FirewallHost {
		return hostchange.FirewallHost{Env: hostfirewall.Env{FS: h.fs, IsRoot: func() bool { return h.root },
			Run: func(context.Context, string, ...string) ([]byte, error) { return []byte(h.ufw + "\n"), nil }}}
	}
	netSources = func() netshow.Sources {
		return netshow.Sources{StatePath: filepath.Join(dir, "network.json"), Resolver: h.dns, Interfaces: func() ([]netshow.Interface, error) {
			return []netshow.Interface{{Name: "eth0", Addrs: []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24")}}}, nil
		}}
	}
	return h
}

func (h *importHost) installProxy() {
	h.t.Helper()
	dir := recipe.StackDir("traefik")
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services: {}\n"), 0o644)); err != nil {
		h.t.Fatal(err)
	}
}

func (f *importFixture) preview(t *testing.T) (stackimport.Route, stackimport.Port, stackimport.Preview) {
	t.Helper()
	p, err := previewImport(context.Background(), stackimport.Options{File: f.file, Passphrase: f.pass, Folder: f.folder})
	if err != nil || len(p.Routes) != 1 || len(p.Ports) != 1 {
		t.Fatalf("%+v, %v", p, err)
	}
	return p.Routes[0], p.Ports[0], p
}

func writeRoutes(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(routeListFile(), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const takenRoute = `{"version":1,"routes":[{"domain":"shop.example.test","target":{"kind":"host","port":80},"cert":"acme"}]}`

func TestThePreviewReadsWhatTheHostSaysToARoute(t *testing.T) {
	f := newImportFixture(t)
	h := useImportHost(t)
	startFakeService(t, f.handlers)
	if r, _, p := f.preview(t); r.Code != stackimport.RouteNoProxy || r.DNS != netshow.DNSNone || !p.CanImport() {
		t.Errorf("no proxy: %+v, blocks %+v", r, p.Blocks)
	}
	h.installProxy()
	h.dns["ip4 shop.example.test"] = []netip.Addr{netip.MustParseAddr("192.0.2.99")}
	r, _, p := f.preview(t)
	if r.State != stackimport.StateSetUp || r.DNS != netshow.DNSElsewhere || slices.ContainsFunc(p.NotChecked, func(n control.StackMoveUnchecked) bool { return n.What == "routes-ports" }) {
		t.Errorf("a proxy: %+v, not checked %+v", r, p.NotChecked)
	}
	for _, want := range []string{"certificate acme: is set up", "points to 192.0.2.99", "qhost sets no DNS record", `port 5432 of db, for the reason "demo shop": is set up`} {
		if !strings.Contains(importText(p), want) {
			t.Errorf("%q is missing in %s", want, importText(p))
		}
	}
	h.dns["ip4 shop.example.test"] = []netip.Addr{netip.MustParseAddr("192.0.2.10")}
	writeRoutes(t, takenRoute)
	if r, _, p = f.preview(t); r.Code != stackimport.RouteTaken || r.DNS != "" || !p.CanImport() || !strings.Contains(importText(p), "CONFLICT, not set up") {
		t.Errorf("a taken domain: %+v", r)
	}
	writeRoutes(t, "{")
	if r, _, _ = f.preview(t); r.State != stackimport.StateUnchecked || r.DNS != netshow.DNSHere {
		t.Errorf("a list that cannot be read: %+v", r)
	}
}

func TestThePreviewReadsWhatTheHostSaysToAPort(t *testing.T) {
	f := newImportFixture(t)
	h := useImportHost(t)
	startFakeService(t, f.handlers)
	check := func(what, state, code string) {
		t.Helper()
		if _, x, p := f.preview(t); x.State != state || x.Code != code || !p.CanImport() {
			t.Errorf("%s: %+v", what, x)
		}
	}
	check("free", stackimport.StateSetUp, "")
	h.fs["etc/ufw/user.rules"] = &fstest.MapFile{Data: []byte("### tuple ### allow tcp 5432 0.0.0.0/0 any 0.0.0.0/0 in\n")}
	check("open", stackimport.StateThere, stackimport.PortThere)
	h.root = false
	check("without root and without a list", stackimport.StateUnchecked, stackimport.PortUnreadable)
	if err := os.WriteFile(h.ports, hostfirewall.PortsFileContent([]hostfirewall.OpenPort{{Port: 5432, Protocol: "tcp"}}, false), 0o644); err != nil {
		t.Fatal(err)
	}
	check("without root with the list", stackimport.StateThere, stackimport.PortThere)
	h.ufw = "inactive"
	check("no firewall", stackimport.StateNotPossible, stackimport.PortNoFirewall)
}

func TestThePreviewFindsLabelsAndTakenPorts(t *testing.T) {
	f := newImportFixture(t)
	h := useImportHost(t)
	h.installProxy()
	f.handlers[control.ContainerListCommand] = func(json.RawMessage) any {
		return control.ContainerListResult{Groups: []control.ContainerGroup{{Name: "blog", Containers: []control.ContainerSummary{{Name: "blog-app-1", EngineState: "running"}, {Name: "web-caddy-1", EngineState: "running"}}}}}
	}
	f.handlers[control.ContainerGetCommand] = func(raw json.RawMessage) any {
		d := control.ContainerDetail{Project: "blog", Labels: map[string]string{"traefik.http.routers.x.rule": "Host(`shop.example.test`)"}}
		if strings.Contains(string(raw), "caddy") {
			d = control.ContainerDetail{ContainerSummary: control.ContainerSummary{Name: "web-caddy-1", Image: "caddy:2"}}
		}
		return d
	}
	startFakeService(t, f.handlers)
	r, _, p := f.preview(t)
	if r.Code != stackimport.RouteLabels || !slices.ContainsFunc(p.NotChecked, func(n control.StackMoveUnchecked) bool { return strings.Contains(n.Reason, "web-caddy-1 is a Caddy") }) {
		t.Errorf("labels: %+v, not checked %+v", r, p.NotChecked)
	}

	h.containers = []firewall.Container{{Engine: "system", Name: "other-db-1", Ports: []control.ContainerPort{{PublicPort: 5432, Protocol: "tcp"}}}}
	code, _, errOut := f.run(t, "--confirm", "--yes")
	if code == 0 || f.args != nil || !strings.Contains(errOut, "taken on this host already") || !strings.Contains(errOut, "other-db-1") {
		t.Errorf("a taken port: code %d, stderr %q", code, errOut)
	}
	h.containers = nil
	h.fs["proc/net/tcp"] = &fstest.MapFile{Data: []byte("head\n 0: 00000000:1538 00000000:0000 0A 00000000:00000000 00:00000000 00000000 0 0 77 1\n")}
	if _, _, p = f.preview(t); p.CanImport() {
		t.Errorf("a socket: blocks %+v", p.Blocks)
	}
}

// The step looks again when the stack runs: what came up meanwhile is a conflict, and the stack's own port is none.
func TestTheStepLooksAtTheHostAgainBeforeItSetsUp(t *testing.T) {
	f := newImportFixture(t)
	h := useImportHost(t)
	h.installProxy()
	startFakeService(t, f.handlers)
	archive, err := stackimport.Read(context.Background(), stackimport.Options{File: f.file, Passphrase: f.pass, Folder: f.folder})
	if err != nil {
		t.Fatal(err)
	}
	setup := importSetup(archive)
	h.containers = []firewall.Container{{Engine: "system", Name: "shop-db-1", Ports: []control.ContainerPort{{PublicPort: 5432, Protocol: "tcp"}}}}
	got := setup(context.Background())
	if len(got) != 2 || !slices.Equal(got[0].Action, []string{hostchange.ActionRouteAdd, "shop.example.test", "acme", "stack", "shop", "db", "5432"}) || !slices.Equal(got[1].Action, []string{hostchange.ActionFirewallOpen, "5432", "tcp", "demo shop"}) {
		t.Fatalf("setup = %+v", got)
	}
	writeRoutes(t, takenRoute)
	if got = setup(context.Background()); got[0].Action != nil || got[0].Result != hostchange.SetupNot || got[0].Command == "" {
		t.Errorf("a route that came up meanwhile: %+v", got[0])
	}
}

func TestTheReportOfTheImportNamesWhatWasSetUp(t *testing.T) {
	want := hostchange.StackImportSetup{Kind: hostchange.SetupRoute, Name: "shop.example.test", Result: hostchange.SetupNot, Reason: "demo", Command: "by hand"}
	for _, f := range []output.Format{output.FormatJSON, output.FormatTOON, output.FormatTable, output.FormatCompact} {
		var b strings.Builder
		if err := output.Encode(&b, f, output.Object{Fields: []output.Field{importSetupField(f, []hostchange.StackImportSetup{want})}}); err != nil || !strings.Contains(b.String(), "not-set-up") ||
			f == output.FormatJSON && !strings.Contains(b.String(), `"command":"by hand"`) {
			t.Errorf("%s: %q, %v", f, b.String(), err)
		}
	}
	if v := importSetupField("table", []hostchange.StackImportSetup{want}).Value; v != "route shop.example.test not-set-up" {
		t.Errorf("text = %v", v)
	}
}

func TestTheExportWritesThePortAndTheCertificateOfARoute(t *testing.T) {
	c := exportContent(control.StackExportParts{Check: control.StackMoveCheckResult{Engine: "system", Routes: []control.StackMoveRoute{{Domain: "shop.example.test", Service: "web", Port: 8080, Cert: "acme"}}}},
		hostchange.StackExportRequest{Stack: "shop"})
	if want := (stackarchive.Route{Domain: "shop.example.test", Service: "web", Port: 8080, Cert: "acme"}); c.Manifest.Routes[0] != want {
		t.Errorf("routes = %+v", c.Manifest.Routes)
	}
}
