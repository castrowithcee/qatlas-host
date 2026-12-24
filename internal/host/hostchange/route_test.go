package hostchange

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

type routeExec struct {
	runs int
	ufw  *routeUfw
	fwd  *routeFirewalld
}

func (e *routeExec) Run(_ context.Context, c Command) ([]byte, error) {
	e.runs++
	switch {
	case c.Argv[0] == hostfirewall.FirewallCmd:
		return nil, e.fwd.change(c)
	case c.Builtin && c.Argv[0] == stepFileWrite:
		return nil, e.fwd.write(c)
	case !c.Builtin:
		return nil, e.ufw.run(c)
	}
	return nil, runRouteStep(c)
}

// installProxyStack makes the stack folder of a proxy with its compose file, which is what marks the proxy installed.
func installProxyStack(t *testing.T, root, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name, "compose.yaml"), []byte("name: "+name+"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
}

type routeWorld struct {
	t      *testing.T
	f      *fakeStacks
	runner *Runner
	ufw    *routeUfw
}

// newRouteWorld is a stack root below a temporary folder, with the stack of the proxy in it when withProxy is set.
func newRouteWorld(t *testing.T, withProxy bool) *routeWorld {
	t.Helper()
	dir := t.TempDir()
	f := &fakeStacks{root: filepath.Join(dir, "srv", "stacks"), committed: map[string]string{}, secrets: map[string]string{}}
	if err := f.add(); err != nil {
		t.Fatal(err)
	}
	if withProxy {
		installProxyStack(t, f.root, "traefik")
	}
	oldRoot, oldSvc, oldGw, oldFw, oldAddrs := recipe.StackRoot, stackService, routeGateway, routeFirewall, hostAddrs
	recipe.StackRoot, stackService = f.root, f
	ufw := newRouteUfw(t, dir)
	routeFirewall, hostAddrs = ufw.host, func() ([]net.Addr, error) { return nil, nil }
	t.Cleanup(func() {
		recipe.StackRoot, stackService, routeGateway, routeFirewall, hostAddrs = oldRoot, oldSvc, oldGw, oldFw, oldAddrs
	})
	r := NewRegistry()
	if err := RegisterRouteActions(r); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(dir, "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return &routeWorld{t: t, f: f, ufw: ufw, runner: &Runner{Registry: r, Journal: j, Exec: &routeExec{ufw: ufw}, SudoUID: 1000,
		Now: func() time.Time { clock = clock.Add(time.Second); return clock }}}
}

func (w *routeWorld) apply(action string, args ...string) (Result, error) {
	return w.runner.Apply(context.Background(), action, args, nil)
}

// refused says the action did not change anything: it returned an error or ended in a result other than applied.
func (w *routeWorld) refused(action string, args ...string) error {
	res, err := w.apply(action, args...)
	if err == nil && res.Entry.Result != ResultApplied {
		err = errors.New(res.Entry.Error)
	}
	return err
}

func (w *routeWorld) mustApply(action string, args ...string) Result {
	w.t.Helper()
	res, err := w.apply(action, args...)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		w.t.Fatalf("%s: %v %+v", action, err, res.Entry)
	}
	return res
}

func (w *routeWorld) has(path string) bool {
	_, err := os.Stat(filepath.Join(w.f.root, path))
	return err == nil
}

const (
	appFile = "traefik/dynamic/qhost-app.example.org.yml"
	appHost = "app.example.org"

	overrideFile = "traefik/compose.override.yaml"
)

func TestRouteAddWritesListAndProxyFileAndCommitsBoth(t *testing.T) {
	w := newRouteWorld(t, true)
	w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
	if !w.has(routeListRel) || !w.has(appFile) {
		t.Fatalf("list or file missing")
	}
	data, _ := os.ReadFile(filepath.Join(w.f.root, appFile))
	if !strings.Contains(string(data), `url: "http://web.shop.qhost:8080"`) || !strings.HasPrefix(string(data), "# Written by qhost") {
		t.Errorf("file:\n%s", data)
	}
	if len(w.f.commits) != 1 || strings.Join(w.f.commits[0], " ") != routeListRel+" "+appFile+" "+overrideFile {
		t.Errorf("commits %v", w.f.commits)
	}
	if len(w.f.confirmed) != 0 {
		t.Errorf("a route confirmed stacks: %v", w.f.confirmed)
	}
	if _, committed := w.f.committed[appFile]; !committed {
		t.Error("the proxy file is not committed")
	}
}

func TestRouteRemoveDeletesOnlyTheFileOfTheRoute(t *testing.T) {
	w := newRouteWorld(t, true)
	w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
	w.mustApply(ActionRouteAdd, "b.example.org", "internal", "stack", "blog", "app", "80")
	hand := filepath.Join(w.f.root, "traefik/dynamic/mine.yml")
	if err := os.WriteFile(hand, []byte("x: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.mustApply(ActionRouteRemove, appHost)
	if w.has(appFile) || !w.has("traefik/dynamic/qhost-b.example.org.yml") || !w.has("traefik/dynamic/mine.yml") {
		t.Fatal("wrong files left")
	}
	if _, ok := w.f.committed[appFile]; ok {
		t.Error("the removal is not committed")
	}
	if err := w.refused(ActionRouteRemove, appHost); err == nil {
		t.Error("removing a route that is not there succeeded")
	}
}

func TestRouteUndoPutsTheListAndFilesBack(t *testing.T) {
	w := newRouteWorld(t, true)
	first := w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
	second := w.mustApply(ActionRouteAdd, "b.example.org", "acme", "stack", "blog", "app", "80")
	if _, err := w.runner.Undo(context.Background(), second.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if w.has("traefik/dynamic/qhost-b.example.org.yml") || !w.has(appFile) {
		t.Fatal("undo of the second route left the wrong files")
	}
	if _, err := w.runner.Undo(context.Background(), first.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if w.has(routeListRel) || w.has(appFile) {
		t.Fatal("undo of the first route left a file")
	}
	if left, _ := w.f.Changed(context.Background(), w.f.root, []string{routeListRel, appFile}); len(left) != 0 {
		t.Errorf("not committed after undo: %v", left)
	}
}

func TestRouteWithoutProxyKeepsTheListAndSyncWritesTheFilesLater(t *testing.T) {
	w := newRouteWorld(t, false)
	w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
	if !w.has(routeListRel) || w.has("traefik") {
		t.Fatal("the proxy folder was made or the list is missing")
	}
	installProxyStack(t, w.f.root, "traefik")
	w.mustApply(ActionRouteSync)
	if !w.has(appFile) {
		t.Fatal("sync wrote no file")
	}
}

func TestRouteToTheHostNeedsTheGateway(t *testing.T) {
	w := newRouteWorld(t, true)
	if err := w.refused(ActionRouteAdd, appHost, "internal", "host", "3000"); err == nil || !strings.Contains(err.Error(), "gateway") {
		t.Fatalf("without a gateway: %v", err)
	}
	if w.has(routeListRel) || w.has(appFile) {
		t.Fatal("a failed add left files")
	}
	SetRouteGateway(func() (string, error) { return "172.30.0.1", nil })
	w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	data, _ := os.ReadFile(filepath.Join(w.f.root, appFile))
	if !strings.Contains(string(data), "http://172.30.0.1:3000") {
		t.Errorf("file:\n%s", data)
	}
}

func TestRouteActionsRefuseBadArguments(t *testing.T) {
	w := newRouteWorld(t, true)
	for name, args := range map[string][]string{
		"wildcard":     {"*.example.org", "acme", "host", "80"},
		"idn":          {"bücher.example.org", "acme", "host", "80"},
		"cert":         {appHost, "none", "host", "80"},
		"port":         {appHost, "acme", "host", "99999"},
		"port text":    {appHost, "acme", "host", "http"},
		"injection":    {appHost, "acme", "stack", "shop", "web\n- url: http://evil", "80"},
		"stack path":   {appHost, "acme", "stack", "../x", "web", "80"},
		"missing part": {appHost, "acme", "stack", "shop", "80"},
		"extra":        {appHost, "acme", "host", "80", "more"},
	} {
		if err := w.refused(ActionRouteAdd, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := w.refused(ActionRouteRemove, "bad domain"); err == nil {
		t.Error("remove accepted a bad domain")
	}
	if w.has(routeListRel) {
		t.Error("a refused change wrote the list")
	}
}

func TestRouteAddRefusesADuplicateAndKeepsTheFiles(t *testing.T) {
	w := newRouteWorld(t, true)
	w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
	if err := w.refused(ActionRouteAdd, "APP.example.org", "acme", "stack", "other", "web", "80"); err == nil {
		t.Fatal("a second route for the domain was accepted")
	}
	data, _ := os.ReadFile(filepath.Join(w.f.root, appFile))
	if !strings.Contains(string(data), "http://web.shop.qhost:8080") {
		t.Errorf("the file changed:\n%s", data)
	}
}

func TestRouteStepRefusesWrongArguments(t *testing.T) {
	newRouteWorld(t, true)
	for _, argv := range [][]string{{stepRouteApply}, {stepRouteApply, "add"}, {stepRouteApply, "remove"}, {stepRouteApply, "drop", "x"}, {stepRouteRestore, "x"}} {
		if err := runRouteStep(Command{Argv: argv, Builtin: true}); err == nil {
			t.Errorf("%v accepted", argv)
		}
	}
}

func TestRouteToAStackJoinsItAndTheProxyLeavesWithTheLastRoute(t *testing.T) {
	w := newRouteWorld(t, true)
	w.mustApply(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
	w.mustApply(ActionRouteAdd, "b.example.org", "acme", "stack", "blog", "web", "80")
	w.mustApply(ActionRouteAdd, "c.example.org", "acme", "stack", "shop", "api", "80")
	if got := strings.Join(w.f.joins, " "); got != "shop/web blog/web shop/api" {
		t.Fatalf("joins %q", got)
	}
	data, _ := os.ReadFile(filepath.Join(w.f.root, overrideFile))
	if !strings.Contains(string(data), "- qhost-proxy-blog") || !strings.Contains(string(data), "- qhost-proxy-shop") {
		t.Fatalf("override:\n%s", data)
	}
	w.mustApply(ActionRouteRemove, appHost)
	if !strings.Contains(readRoute(w, overrideFile), "qhost-proxy-shop") {
		t.Error("the proxy left a network that a route still uses")
	}
	w.mustApply(ActionRouteRemove, "c.example.org")
	if got := readRoute(w, overrideFile); strings.Contains(got, "qhost-proxy-shop") || !strings.Contains(got, "qhost-proxy-blog") {
		t.Errorf("after the last route to shop:\n%s", got)
	}
	w.mustApply(ActionRouteRemove, "b.example.org")
	if w.has(overrideFile) {
		t.Error("the override file stayed without a route")
	}
	if _, ok := w.f.committed[overrideFile]; ok {
		t.Error("the removal of the override file is not committed")
	}
}

func readRoute(w *routeWorld, path string) string {
	b, _ := os.ReadFile(filepath.Join(w.f.root, path))
	return string(b)
}

func TestRouteToAHostJoinsNothingAndWritesNoOverride(t *testing.T) {
	w := newRouteWorld(t, true)
	SetRouteGateway(func() (string, error) { return "172.30.0.1", nil })
	w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	if len(w.f.joins) != 0 || w.has(overrideFile) {
		t.Errorf("joins %v, override %v", w.f.joins, w.has(overrideFile))
	}
}

func TestRouteAddChangesNothingWhenTheJoinFails(t *testing.T) {
	for name, set := range map[string]func(*fakeStacks){
		"service refuses": func(f *fakeStacks) { f.joinErr = errors.New("no such service") },
		"held in compose": func(f *fakeStacks) { f.joinState = "compose" },
	} {
		w := newRouteWorld(t, true)
		set(w.f)
		err := w.refused(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080")
		if err == nil || w.has(routeListRel) || w.has(appFile) || w.has(overrideFile) {
			t.Errorf("%s: err %v, files written", name, err)
		}
	}
}

func TestRouteAddRefusesAnOverrideFileThatQhostDidNotWrite(t *testing.T) {
	w := newRouteWorld(t, true)
	if err := os.WriteFile(filepath.Join(w.f.root, overrideFile), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.refused(ActionRouteAdd, appHost, "acme", "stack", "shop", "web", "8080"); err == nil {
		t.Fatal("the user's override file was replaced")
	}
	if readRoute(w, overrideFile) != "services: {}\n" {
		t.Error("the user's override file changed")
	}
}
