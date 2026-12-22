package hostchange

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// setupExec runs the import and the route steps for real and leaves the rest to the invented firewall.
type setupExec struct {
	w  *importWorld
	fw *fwWorld
}

func (e setupExec) Run(ctx context.Context, c Command) ([]byte, error) {
	switch {
	case c.Argv[0] == stepStackImport:
		return runSystemBuiltin(ctx, c)
	case routeSteps[c.Argv[0]]:
		if c.Argv[0] == stepRouteApply {
			if err := e.w.step("route " + c.Argv[2]); err != nil {
				return nil, err
			}
		}
		return nil, runRouteStep(c)
	case c.Argv[0] == "ufw":
		e.w.calls = append(e.w.calls, "ufw "+c.Argv[2])
	}
	return e.fw.Run(ctx, c)
}

func (e setupExec) RunLive(ctx context.Context, c Command, out io.Writer) error {
	_, err := e.Run(context.WithValue(ctx, liveKey{}, out), c)
	return err
}

// newSetupWorld is an import of a stack with two routes and a port on a host with a proxy and ufw.
func newSetupWorld(t *testing.T) (*importWorld, *fwWorld) {
	t.Helper()
	newRouteWorld(t, true)
	fw, _ := newFirewallFixture(t, "ufw")
	w := newImportWorld(t)
	if err := RegisterRouteActions(w.runner.Registry); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFirewallActions(w.runner.Registry, fw.host()); err != nil {
		t.Fatal(err)
	}
	w.runner.Exec = setupExec{w, fw}
	w.parts.Setup = func(ctx context.Context) []StackImportSetup {
		if ctx.Err() != nil {
			t.Error("the look at the host depends on the context of the import")
		}
		route := func(domain string) StackImportSetup {
			return StackImportSetup{Kind: SetupRoute, Name: domain, Command: "by hand " + domain, Action: []string{ActionRouteAdd, domain, "acme", "stack", "shop", "web", "8080"}}
		}
		return []StackImportSetup{{Kind: SetupPort, Name: "8080/tcp", Command: "by hand 8080", Action: []string{ActionFirewallOpen, "8080", "tcp", "demo shop"}},
			route("a.example.org"), route("b.example.org"), {Kind: SetupRoute, Name: "c.example.org", Result: SetupNot, Reason: "taken", Command: "by hand c"}, {Kind: SetupPort, Name: "443/tcp", Result: SetupThere}}
	}
	return w, fw
}

func (w *importWorld) applySetup() (map[string]StackImportSetup, Result) {
	w.t.Helper()
	var done []StackImportSetup
	res, err := w.runner.Apply(WithStackImportSetup(context.Background(), &done), ActionStackImport, []string{w.file, w.folder, strings.Repeat("ab", 32)}, []byte(`{"passphrase":"`+w.pass+`"}`))
	if err != nil || res.Entry.Result != ResultApplied {
		w.t.Fatalf("the import does not stand: %+v, %v", res, err)
	}
	if _, err := os.Lstat(filepath.Join(w.folder, "compose.yaml")); err != nil || !w.volumes["shop_db"] || !w.bound || slices.Contains(w.calls, "remove shop") {
		w.t.Errorf("the import was taken back: %v, calls %q", err, w.calls)
	}
	out := map[string]StackImportSetup{}
	for _, s := range done {
		out[s.Name] = s
	}
	return out, res
}

func proxyDomains(t *testing.T) []string {
	t.Helper()
	data, err := routes.ReadFile(filepath.Join(recipe.StackRoot, routes.ListRel))
	if err != nil {
		t.Fatal(err)
	}
	l, err := routes.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range l.Routes {
		out = append(out, r.Domain)
	}
	return out
}

func TestStackImportSetsUpRoutesThenPortsAfterItsOnlyRun(t *testing.T) {
	w, fw := newSetupWorld(t)
	done, _ := w.applySetup()
	at := slices.Index(w.calls, "start")
	if want := []string{"start", "route a.example.org", "route b.example.org", "ufw 8080/tcp"}; at < 0 || !slices.Equal(w.calls[at:], want) {
		t.Errorf("calls = %q", w.calls)
	}
	if got := proxyDomains(t); !slices.Equal(got, []string{"a.example.org", "b.example.org"}) {
		t.Errorf("routes = %q", got)
	}
	if !slices.Contains(fw.list(t), hostfirewall.OpenPort{Port: 8080, Protocol: "tcp", Reason: "demo shop"}) {
		t.Errorf("ports = %+v", fw.list(t))
	}
	for name, want := range map[string]string{"a.example.org": SetupDone, "8080/tcp": SetupDone, "c.example.org": SetupNot, "443/tcp": SetupThere} {
		if done[name].Result != want {
			t.Errorf("%s: %+v", name, done[name])
		}
	}
	if done["a.example.org"].Command != "" || !strings.Contains(done["a.example.org"].Reason, "DNS record") || done["c.example.org"].Command != "by hand c" {
		t.Errorf("setup = %+v", done)
	}
	for _, want := range []string{"route a.example.org: set up", "route c.example.org: NOT set up; taken. By hand: by hand c", "port 443/tcp: there already", "stands"} {
		if !strings.Contains(w.live.String(), want) {
			t.Errorf("%q is missing in %s", want, w.live.String())
		}
	}
}

func TestStackImportJoinsTheServiceBeforeTheFirstRun(t *testing.T) {
	w, _ := newSetupWorld(t)
	stacks := stackService.(*fakeStacks)
	w.at = func(step string) {
		if step == "load" && len(stacks.joins) != 0 || step == "start" && !slices.Equal(stacks.joins, []string{"shop/web"}) {
			t.Errorf("joins at %s: %q", step, stacks.joins)
		}
	}
	w.applySetup()
}

// Each change has an entry of its own, which undo takes back; the one of the import stays complete.
func TestStackImportLeavesAnEntryForEachRouteAndPort(t *testing.T) {
	w, _ := newSetupWorld(t)
	w.applySetup()
	entries, err := w.runner.Journal.List()
	if err != nil || len(entries) != 4 {
		t.Fatalf("journal = %+v, %v", entries, err)
	}
	for _, e := range entries {
		if e.Result != ResultApplied || e.Reversible != (e.Action != ActionStackImport) {
			t.Errorf("entry = %+v", e)
		}
	}
}

func TestStackImportStandsWhenARouteOrAPortFails(t *testing.T) {
	w, fw := newSetupWorld(t)
	w.fail, fw.ufwBroken = "route a.example.org", true
	done, _ := w.applySetup()
	if got := proxyDomains(t); !slices.Equal(got, []string{"b.example.org"}) {
		t.Errorf("routes = %q", got)
	}
	for _, name := range []string{"a.example.org", "8080/tcp"} {
		if s := done[name]; s.Result != SetupNot || !strings.Contains(s.Reason, "failed") || !strings.HasPrefix(s.Command, "by hand") {
			t.Errorf("%s: %+v", name, s)
		}
	}
	if done["b.example.org"].Result != SetupDone {
		t.Errorf("setup = %+v", done)
	}
}

func TestStackImportStandsWhenTheServiceCannotJoinBeforeTheFirstRun(t *testing.T) {
	// The join fails before the run only: the route stands, but needs another rollout.
	w, _ := newSetupWorld(t)
	stacks := stackService.(*fakeStacks)
	stacks.joinErr = errors.New("the demo join failed")
	w.at = func(step string) {
		if step == "start" {
			stacks.joinErr = nil
		}
	}
	done, _ := w.applySetup()
	if s := done["a.example.org"]; s.Result != SetupPending || s.Command != "sudo qhost stack deploy shop" || !strings.Contains(s.Reason, "the demo join failed") || done["8080/tcp"].Result != SetupDone || len(proxyDomains(t)) != 2 {
		t.Errorf("a join that came late: %+v", done)
	}

	// The compose files hold the join: there is no alias for the route, so it is not set up.
	w, _ = newSetupWorld(t)
	stackService.(*fakeStacks).joinState = JoinHeldInCompose
	done, _ = w.applySetup()
	if s := done["a.example.org"]; s.Result != SetupNot || s.Command != "by hand a.example.org" || !strings.Contains(s.Reason, "join the network of the proxy themselves") || done["8080/tcp"].Result != SetupDone || len(proxyDomains(t)) != 0 {
		t.Errorf("a join in the compose files: %+v", done)
	}
}

func TestStackImportStandsWhenItIsInterruptedWhileItSetsUp(t *testing.T) {
	w, _ := newSetupWorld(t)
	w.at = func(step string) {
		if step == "route a.example.org" {
			_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
			testwait.Until(t, 10*time.Second, "the interrupt of the import", func() bool { return w.running.Err() != nil })
		}
	}
	done, _ := w.applySetup()
	if got := proxyDomains(t); !slices.Equal(got, []string{"a.example.org"}) || done["a.example.org"].Result != SetupDone {
		t.Errorf("the route under way: %q, %+v", got, done)
	}
	for _, name := range []string{"b.example.org", "8080/tcp"} {
		if s := done[name]; s.Result != SetupNot || !strings.Contains(s.Reason, "interrupted") || s.Command == "" {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestAFailedImportNeverReachesTheRoutes(t *testing.T) {
	w, fw := newSetupWorld(t)
	w.fail = "start"
	if res, err := w.apply(); err != nil || res.Entry.Result != ResultFailed || len(proxyDomains(t)) != 0 || len(fw.calls) != 0 {
		t.Errorf("%+v, %v, %q", res, err, fw.calls)
	}
	w.nothingLeft()
}

func TestOpenPortsReadsTheFirewallThatLeads(t *testing.T) {
	fw, _ := newFirewallFixture(t, "ufw")
	if got, err := fw.host().OpenPorts(context.Background()); err != nil || len(got) != 1 || got[0].Port != 2222 || fw.host().Leads(context.Background()) != nil {
		t.Errorf("ufw: %+v, %v", got, err)
	}
	fw, _ = newFirewallFixture(t, "none")
	if _, err := fw.host().OpenPorts(context.Background()); err == nil || fw.host().Leads(context.Background()) == nil {
		t.Error("a host without a firewall")
	}
}

func TestStackImportJoinsEachServiceOfItsRoutesBeforeTheFirstRun(t *testing.T) {
	w, _ := newSetupWorld(t)
	setup := w.parts.Setup
	w.parts.Setup = func(ctx context.Context) []StackImportSetup {
		list := setup(ctx)
		for i := range list {
			if list[i].Name == "b.example.org" {
				list[i].Action = []string{ActionRouteAdd, "b.example.org", "acme", "stack", "shop", "api", "8080"}
			}
		}
		return list
	}
	stacks := stackService.(*fakeStacks)
	done, _ := w.applySetup()
	for _, name := range []string{"a.example.org", "b.example.org"} {
		if done[name].Result != SetupDone {
			t.Errorf("%s: %+v", name, done[name])
		}
	}
	slices.Sort(stacks.joins)
	if joins := slices.Compact(stacks.joins); !slices.Equal(joins, []string{"shop/api", "shop/web"}) {
		t.Errorf("joins = %q", stacks.joins)
	}
}
