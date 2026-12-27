package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// routeFirewalld plays firewalld with the zone public and its rich rules on an invented host below a temporary root.
type routeFirewalld struct {
	root  string
	rich  map[string][]string
	calls []string
}

// useFirewalld makes firewalld lead the firewall of w in place of ufw.
func (w *routeWorld) useFirewalld() *routeFirewalld {
	w.t.Helper()
	f := &routeFirewalld{root: w.ufw.root, rich: map[string][]string{}}
	if err := os.MkdirAll(filepath.Join(f.root, "etc/qhost"), 0o755); err != nil {
		w.t.Fatal(err)
	}
	w.runner.Exec.(*routeExec).fwd = f
	routeFirewall = f.host
	SetRouteGateway(routes.ProxyGateway)
	return f
}

func (f *routeFirewalld) host() FirewallHost {
	return FirewallHost{Root: f.root, Env: hostfirewall.Env{
		FS:     os.DirFS(f.root),
		IsRoot: func() bool { return true },
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			line := strings.Join(args, " ")
			switch {
			case name == "systemctl" && strings.HasSuffix(line, "firewalld"):
				return []byte("active\n"), nil
			case name != hostfirewall.FirewallCmd:
				return []byte("inactive\n"), errors.New("exit status 3")
			case line == "--get-default-zone":
				return []byte("public\n"), nil
			case line == "--zone=public --list-rich-rules":
				return []byte(strings.Join(f.rich[layerRuntime], "\n") + "\n"), nil
			case line == "--permanent --zone=public --list-rich-rules":
				return []byte(strings.Join(f.rich[layerPermanent], "\n") + "\n"), nil
			}
			return nil, fmt.Errorf("unexpected firewall-cmd %s", line)
		},
	}, SSHPorts: func(context.Context) ([]int, error) { return []int{2222}, nil }}
}

func (f *routeFirewalld) change(c Command) error {
	f.calls = append(f.calls, strings.Join(c.Argv, " "))
	args, layer := c.Argv[1:], layerRuntime
	if args[0] == "--permanent" {
		args, layer = args[1:], layerPermanent
	}
	if len(args) != 2 || args[0] != "--zone=public" {
		return fmt.Errorf("unexpected change %v", c.Argv)
	}
	if r, ok := strings.CutPrefix(args[1], "--add-rich-rule="); ok {
		if !slices.Contains(f.rich[layer], r) {
			f.rich[layer] = append(f.rich[layer], r)
		}
		return nil
	}
	r, ok := strings.CutPrefix(args[1], "--remove-rich-rule=")
	if !ok || !slices.Contains(f.rich[layer], r) {
		return fmt.Errorf("unexpected change %v", c.Argv)
	}
	f.rich[layer] = slices.DeleteFunc(f.rich[layer], func(q string) bool { return q == r })
	return nil
}

func (f *routeFirewalld) write(c Command) error {
	var in writeInput
	if err := json.Unmarshal(c.Secret, &in); err != nil || c.Argv[1] != f.root+hostfirewall.ReasonsFile {
		return fmt.Errorf("unexpected write to %v: %w", c.Argv, err)
	}
	return os.WriteFile(c.Argv[1], in.Content, 0o644)
}

func (f *routeFirewalld) reason(t *testing.T, port int) string {
	t.Helper()
	reasons, _, err := hostfirewall.ReadReasons(os.DirFS(f.root))
	if err != nil {
		t.Fatal(err)
	}
	return hostfirewall.ReasonOf(reasons, "tcp", port)
}

func (f *routeFirewalld) setReason(t *testing.T, port int, reason string) {
	t.Helper()
	content := hostfirewall.ReasonsFileContent([]hostfirewall.PortReason{{Port: port, Protocol: "tcp", Reason: reason}})
	if err := os.WriteFile(f.root+hostfirewall.ReasonsFile, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// want checks the rules of both configurations.
func (f *routeFirewalld) want(t *testing.T, when string, rules ...string) {
	t.Helper()
	for _, l := range []string{layerRuntime, layerPermanent} {
		if !slices.Equal(f.rich[l], rules) {
			t.Errorf("%s: %s rules %q, want %q", when, l, f.rich[l], rules)
		}
	}
}

const (
	proxyRich  = `rule family="ipv4" source address="10.213.42.0/24" port port="3000" protocol="tcp" accept`
	appReason  = "reverse proxy route to app.example.org"
	otherRoute = "b.example.org"
)

func TestRouteToTheHostWithFirewalldOpensThePortForTheProxyNetworkOnly(t *testing.T) {
	w := newRouteWorld(t, true)
	f := w.useFirewalld()
	plan, err := w.runner.Registry.Preview(ActionRouteAdd, []string{appHost, "internal", "host", "3000"})
	if err != nil || !strings.Contains(plan.Sentence, "in firewalld for the network 10.213.42.0/24 only") || !strings.Contains(plan.Commands[0].Display(), zonePlaceholder) {
		t.Fatalf("preview: %v %q %v", err, plan.Sentence, plan.Commands)
	}
	res := w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	want := []string{"firewall-cmd --zone=public --add-rich-rule=" + proxyRich, "firewall-cmd --permanent --zone=public --add-rich-rule=" + proxyRich}
	if !slices.Equal(f.calls, want) || len(w.ufw.calls) != 0 {
		t.Fatalf("calls %q and of ufw %q, want %q", f.calls, w.ufw.calls, want)
	}
	if got := f.reason(t, 3000); got != appReason {
		t.Errorf("reason %q", got)
	}
	if _, err := os.Stat(f.root + hostfirewall.PortsFile); err == nil {
		t.Error("the list of ports open for everyone was written")
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	f.want(t, "after the undo")
	if f.reason(t, 3000) != "" || w.has(appFile) {
		t.Error("the undo left the reason or the file")
	}
}

func TestRouteRemoveWithFirewalldClosesThePortWhenTheLastRouteGoes(t *testing.T) {
	w := newRouteWorld(t, true)
	f := w.useFirewalld()
	foreign := `rule family="ipv4" source address="192.0.2.0/24" port port="3000" protocol="tcp" accept`
	f.rich[layerRuntime], f.rich[layerPermanent] = []string{foreign}, []string{foreign}
	w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	w.mustApply(ActionRouteAdd, otherRoute, "internal", "host", "3000")
	w.mustApply(ActionRouteRemove, appHost)
	f.want(t, "while another route uses the port", foreign, proxyRich)
	res := w.mustApply(ActionRouteRemove, otherRoute)
	f.want(t, "after the last route", foreign)
	if got := f.reason(t, 3000); got != "" {
		t.Errorf("the reason stayed: %q", got)
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	f.want(t, "after the undo", foreign, proxyRich)
	if got := f.reason(t, 3000); got != appReason {
		t.Errorf("the undo brought the reason %q back", got)
	}
}

func TestRouteWithFirewalldChangesOnlyTheConfigurationThatLacksTheRule(t *testing.T) {
	w := newRouteWorld(t, true)
	f := w.useFirewalld()
	f.rich[layerPermanent] = []string{proxyRich}
	res := w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	f.want(t, "after the route", proxyRich)
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if len(f.rich[layerRuntime]) != 0 || len(f.rich[layerPermanent]) != 1 {
		t.Errorf("the undo took more or less back than the route opened: %q", f.rich)
	}
}

func TestRouteWithFirewalldKeepsTheReasonThePortHad(t *testing.T) {
	w := newRouteWorld(t, true)
	f := w.useFirewalld()
	f.setReason(t, 3000, "by hand")
	w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	w.mustApply(ActionRouteRemove, appHost)
	f.want(t, "after the route went")
	if got := f.reason(t, 3000); got != "by hand" {
		t.Errorf("reason %q", got)
	}
}

func TestRouteRuleOfFirewalldThatCannotBeTakenBackIsRefused(t *testing.T) {
	good := routeRule{Rule: routeRuleOf(3000, appReason), Op: "open", Zone: "public", Layers: []string{layerRuntime}}
	if err := good.usable(); err != nil {
		t.Fatal(err)
	}
	for what, change := range map[string]func(*routeRule){
		"zone that is an option": func(r *routeRule) { r.Zone = "--reload" },
		"layers without a zone":  func(r *routeRule) { r.Zone = "" },
		"unknown layer":          func(r *routeRule) { r.Layers = []string{"x"} },
		"no layer":               func(r *routeRule) { r.Layers = nil },
		"unknown change":         func(r *routeRule) { r.Op = "x" },
		"network":                func(r *routeRule) { r.Rule.CIDR = "0.0.0.0/0" },
	} {
		r := good
		change(&r)
		if r.usable() == nil {
			t.Errorf("%s is accepted", what)
		}
	}
}
