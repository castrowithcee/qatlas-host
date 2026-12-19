package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// removeFixture is a host with the stack shop: a deploy service that answers the plans and results it is given, a route,
// a webhook, open ports and actions that only note their call.
type removeFixture struct {
	t       *testing.T
	plans   []control.StackRemovePlan
	results []any
	args    []control.StackRemoveArgs
	order   []string
	fail    map[string]error
	hook    string
	// handlers are those of the deploy service.
	handlers fakeHandlers
}

func shopPlan() control.StackRemovePlan {
	return control.StackRemovePlan{Stack: "shop", Listed: true, Folder: "/srv/stacks/shop", Source: "/srv/stacks", Entries: []string{"compose.yaml", "data"},
		Changes:    []control.StackRemoveChange{{Path: "shop/notes.txt", Kind: "new"}},
		Containers: []string{"shop-web-1"}, Volumes: []string{"shop_db"}, Blocked: []string{}, Fingerprint: "one",
		Ports: []control.StackRemovePort{{PublishedPort: control.PublishedPort{From: 8080, To: 8081, Protocol: "tcp"}},
			{PublishedPort: control.PublishedPort{From: 443, To: 443, Protocol: "tcp"}, UsedBy: []string{"stack proxy"}}},
		Keeps: []control.StackRemoveKept{{Kind: control.StackKeptVolume, Name: "media", Reason: "the volume is external"}, {Kind: control.StackKeptRuns, Reason: "the runs stay"}}}
}

// restPlan is the plan after the first call: only the record is left.
func restPlan() control.StackRemovePlan {
	p := shopPlan()
	p.Listed, p.Resumed, p.Folder, p.Entries, p.Changes, p.Containers, p.Volumes, p.Fingerprint = false, true, "", nil, nil, nil, nil, "two"
	return p
}

func doneResult(parts ...control.StackRemovePart) control.StackRemoveResult {
	return control.StackRemoveResult{Stack: "shop", Commit: strings.Repeat("a", 40), Complete: true,
		Parts: append([]control.StackRemovePart{{Part: control.StackPartFolder, State: control.StackPartDone, Detail: "/srv/stacks/shop"}}, parts...)}
}

func newRemoveFixture(t *testing.T) *removeFixture {
	t.Helper()
	f := &removeFixture{t: t, plans: []control.StackRemovePlan{shopPlan(), restPlan()}, results: []any{doneResult(), doneResult()}, fail: map[string]error{}}
	handlers := stacksWithTrigger(map[string]string{"shop": "webhook", "blog": "webhook"})
	handlers[control.StackRemovePlanCommand] = func(json.RawMessage) any {
		p := f.plans[0]
		if len(f.plans) > 1 {
			f.plans = f.plans[1:]
		}
		return p
	}
	handlers[control.StackRemoveCommand] = func(raw json.RawMessage) any {
		var a control.StackRemoveArgs
		_ = json.Unmarshal(raw, &a)
		f.args, f.order = append(f.args, a), append(f.order, "service")
		r := f.results[0]
		f.results = f.results[1:]
		return r
	}
	f.handlers = handlers
	startFakeService(t, handlers)
	useHookHostRoot(t, 0)
	acceptLocalRecords(t)
	if code, _, stderr := run(t, "hook-service", "setup", "--confirm", "--yes"); code != 0 {
		t.Fatalf("setup: code %d, stderr %q", code, stderr)
	}
	f.hook, _, _ = addHook(t, "shop")
	addHook(t, "blog")
	useRouteList(t, `{"version":1,"routes":[{"domain":"shop.example.org","cert":"internal","target":{"kind":"stack","stack":"shop","service":"web","port":80}},
{"domain":"blog.example.org","cert":"internal","target":{"kind":"stack","stack":"blog","service":"web","port":80}}]}`)
	f.useActions()
	f.openPorts(`{"port":22,"protocol":"tcp"},{"port":443,"protocol":"tcp"},{"port":8080,"protocol":"tcp"},{"port":8081,"protocol":"tcp"}`)
	return f
}

func (f *removeFixture) openPorts(list string) {
	path := filepath.Join(f.t.TempDir(), "ports.json")
	if err := os.WriteFile(path, []byte(`{"format":2,"container_firewall":false,"ports":[`+list+`]}`), 0o644); err != nil {
		f.t.Fatal(err)
	}
	old := firewallPortsFile
	firewallPortsFile = path
	f.t.Cleanup(func() { firewallPortsFile = old })
}

func (f *removeFixture) useActions() {
	reg := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionRouteRemove, hostchange.ActionFirewallClose} {
		if err := reg.Register(hostchange.Definition{ID: id, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			f.order = append(f.order, id+" "+strings.Join(args, " "))
			return hostchange.Plan{Sentence: "x", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"true"}}}}, f.fail[id]
		}}); err != nil {
			f.t.Fatal(err)
		}
	}
	old := changeEnv
	f.t.Cleanup(func() { changeEnv = old })
	changeEnv = changeEnvironment{registry: func() *hostchange.Registry { return reg }, exec: &backupExec{},
		journalDir: filepath.Join(f.t.TempDir(), "host", "journal"), ownerUID: os.Getuid(), now: time.Now,
		sudoUID: func() int { return 1000 }, record: func(hostchange.AuditEntry) error { return nil }}
}

func (f *removeFixture) hooks() []string {
	cfg, err := deploySetup.host.ReadHooks()
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, h := range cfg.Hooks {
		out = append(out, h.Stack)
	}
	return out
}

// terminal answers the questions with the lines.
func terminal(t *testing.T, lines string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "terminal")
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := isTerminal
	isTerminal = func(*os.File) bool { return true }
	t.Cleanup(func() { isTerminal = old; _ = in.Close() })
	useStdin(t, in)
}

// untouched checks that nothing on the host and in the service was asked to change.
func (f *removeFixture) untouched(what string) {
	f.t.Helper()
	if len(f.order) != 0 || !slices.Equal(f.hooks(), []string{"shop", "blog"}) {
		f.t.Fatalf("%s: calls %v, hooks %v", what, f.order, f.hooks())
	}
}

func TestStackRemovePlanShowsEverythingAndChangesNothing(t *testing.T) {
	f := newRemoveFixture(t)
	code, stdout, stderr := run(t, "stack", "remove", "shop", "--plan", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var got stackRemoveView
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	want := []stackRemoveOpening{{443, "tcp", false, "also published by stack proxy"}, {8080, "tcp", true, ""}, {8081, "tcp", true, ""}}
	if got.Fingerprint != "one" || !slices.Equal(got.Routes, []string{"shop.example.org"}) || !slices.Equal(got.Webhooks, []string{f.hook}) ||
		!slices.Equal(got.FirewallPorts, want) {
		t.Fatalf("plan = %+v", got)
	}
	f.plans = []control.StackRemovePlan{shopPlan()}
	_, stdout, _ = run(t, "stack", "remove", "shop", "--plan")
	for _, w := range []string{"shop-web-1", "shop_db", "/srv/stacks/shop", "shop.example.org", "new: shop/notes.txt", "media: the volume is external", "the runs stay",
		"port 8080/tcp stays open in the firewall unless you have it closed"} {
		if !strings.Contains(stdout, w) {
			t.Errorf("the text lacks %q: %s", w, stdout)
		}
	}
	f.untouched("plan")
}

func TestStackRemoveNeedsTheNameAndNotJustYes(t *testing.T) {
	f := newRemoveFixture(t)
	for _, extra := range [][]string{nil, {"--yes"}, {"--confirm-stack", "blog"}, {"--confirm-stack", "", "--yes"}} {
		f.plans = []control.StackRemovePlan{shopPlan()}
		code, stdout, stderr := run(t, append([]string{"stack", "remove", "shop"}, extra...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "--confirm-stack shop") || !strings.Contains(stderr, "confirmation-required") {
			t.Fatalf("%v: code %d, stdout %q, stderr %q", extra, code, stdout, stderr)
		}
	}
	terminal(t, "y\n")
	if code, _, stderr := run(t, "stack", "remove", "shop"); code != 2 || !strings.Contains(stderr, "cannot be undone") || !strings.Contains(stderr, "not repeated") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	f.untouched("no confirmation")
}

func TestStackRemoveAtATerminalAsksForTheNameAndEachPort(t *testing.T) {
	f := newRemoveFixture(t)
	terminal(t, "shop\ny\n\n")
	code, stdout, stderr := run(t, "stack", "remove", "shop")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if strings.Count(stderr, "Close port") != 2 || strings.Contains(stderr, "Close port 443") {
		t.Errorf("questions: %q", stderr)
	}
	if want := []string{"service", "route.remove shop.example.org", "firewall.close 8080 tcp", "service"}; !slices.Equal(f.order, want) {
		t.Errorf("order = %v, want %v", f.order, want)
	}
	if len(f.args) != 2 || f.args[0] != (control.StackRemoveArgs{Stack: "shop", Confirm: "shop", Fingerprint: "one"}) ||
		f.args[1] != (control.StackRemoveArgs{Stack: "shop", Confirm: "shop", Fingerprint: "two", Finish: true}) {
		t.Errorf("calls = %+v", f.args)
	}
	if !slices.Equal(f.hooks(), []string{"blog"}) {
		t.Errorf("hooks = %v", f.hooks())
	}
	for _, w := range []string{"8081/tcp stays open", "443/tcp stays open in the firewall: also published by stack proxy"} {
		if !strings.Contains(stdout, w) {
			t.Errorf("the result lacks %q: %s", w, stdout)
		}
	}
}

func TestStackRemoveWithoutATerminalClosesOnlyTheNamedPorts(t *testing.T) {
	f := newRemoveFixture(t)
	for port, text := range map[string]string{"443/tcp": "stays open", "22/tcp": "no port of the stack", "8080": "no port of the stack"} {
		f.plans = []control.StackRemovePlan{shopPlan()}
		if code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop", "--close-port", port); code != 2 || !strings.Contains(stderr, text) {
			t.Fatalf("%s: code %d, stderr %q", port, code, stderr)
		}
	}
	f.plans = []control.StackRemovePlan{shopPlan()}
	if code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop", "--fingerprint", "zero"); code == 0 || !strings.Contains(stderr, "plan-changed") {
		t.Fatalf("another plan: code %d, stderr %q", code, stderr)
	}
	f.untouched("a port that cannot be closed or another plan")
	f.plans = []control.StackRemovePlan{shopPlan(), restPlan()}
	code, stdout, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop", "--fingerprint", "one", "--close-port", "8081/tcp", "--output", "json")
	var got control.StackRemoveResult
	if err := json.Unmarshal([]byte(stdout), &got); err != nil || code != 0 || !got.Complete || got.Commit == "" {
		t.Fatalf("code %d, %v, stdout %q, stderr %q", code, err, stdout, stderr)
	}
	if !slices.Contains(f.order, "firewall.close 8081 tcp") || slices.Contains(f.order, "firewall.close 8080 tcp") {
		t.Errorf("order = %v", f.order)
	}
}

// A part that failed is named, the exit code says so, and the service keeps what the next call needs.
func TestStackRemoveNamesWhatIsNotDone(t *testing.T) {
	f := newRemoveFixture(t)
	f.fail[hostchange.ActionRouteRemove] = errors.New("the list is locked")
	first := doneResult(control.StackRemovePart{Part: control.StackPartProxyNetwork, State: control.StackPartFailed, Detail: "the proxy is connected"})
	first.Complete = false
	f.results = []any{first, doneResult(control.StackRemovePart{Part: control.StackPartProxyNetwork, State: control.StackPartDone})}
	code, stdout, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop", "--output", "json")
	if code != 1 || !strings.Contains(stderr, "not completely removed") || !strings.Contains(stderr, "the list is locked") || strings.Contains(stderr, "the proxy is connected") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, `"complete": false`) && !strings.Contains(stdout, `"complete":false`) {
		t.Errorf("stdout %q", stdout)
	}
	if len(f.args) != 2 || f.args[1].Finish {
		t.Errorf("calls = %+v", f.args)
	}
}

func TestStackRemoveLeavesTheHostWhenTheServiceStops(t *testing.T) {
	f := newRemoveFixture(t)
	f.results = []any{control.StackRemoveResult{Stack: "shop", Halted: true, Parts: []control.StackRemovePart{
		{Part: control.StackPartContainers, State: control.StackPartFailed, Detail: "the engine is gone"}}}}
	code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop")
	if code != 1 || !strings.Contains(stderr, "the engine is gone") || !strings.Contains(stderr, "shop.example.org") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !slices.Equal(f.order, []string{"service"}) || len(f.hooks()) != 2 {
		t.Fatalf("order %v, hooks %v", f.order, f.hooks())
	}

	f.order, f.plans = nil, []control.StackRemovePlan{shopPlan()}
	f.results = []any{control.NewError(control.CodePushRejected, "protected branch; nothing was removed")}
	if code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop"); code != 1 || !strings.Contains(stderr, "nothing was removed") || len(f.hooks()) != 2 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

// A new stack of the name that shows up after the first call is not covered by the confirmation.
func TestStackRemoveDoesNotTouchAStackThatCameBack(t *testing.T) {
	f := newRemoveFixture(t)
	f.plans = []control.StackRemovePlan{shopPlan(), shopPlan()}
	code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop")
	if code != 1 || !strings.Contains(stderr, "came back") || len(f.args) != 1 {
		t.Fatalf("code %d, calls %+v, stderr %q", code, f.args, stderr)
	}
}

func TestStackRemoveStopsAtABlockedPlanAndAnAgent(t *testing.T) {
	f := newRemoveFixture(t)
	p := shopPlan()
	p.Blocked = []string{"something is mounted in the folder"}
	f.plans = []control.StackRemovePlan{p}
	if code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop"); code != 1 || !strings.Contains(stderr, "something is mounted") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	old := agentRootEuid
	agentRootEuid = func() int { return 0 }
	t.Cleanup(func() { agentRootEuid = old })
	if code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop", "--agent"); code == 0 || !strings.Contains(stderr, "agent-as-root") || strings.Contains(stderr, "proposal submit") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	f.untouched("blocked")
}

func TestStackRemoveRefusesAStackThatARecipeLeads(t *testing.T) {
	f := newRemoveFixture(t)
	p := shopPlan()
	p.Source, p.Folder = recipe.StackRoot, recipe.StackDir("shop")
	f.plans = []control.StackRemovePlan{p}
	old := softwareEnv
	t.Cleanup(func() { softwareEnv = old })
	state := recipe.NewState()
	softwareEnv.readState = func() (recipe.State, error) { return state, nil }
	if code, out, stderr := run(t, "stack", "remove", "shop", "--plan"); code != 0 || strings.Contains(out, "software remove") {
		t.Fatalf("no recipe leads it: code %d, %q %q", code, out, stderr)
	}
	state = state.With("shop", &recipe.Entry{Origin: recipe.OriginInstalled})
	if code, _, stderr := run(t, "stack", "remove", "shop", "--confirm-stack", "shop"); code == 0 || !strings.Contains(stderr, "sudo qhost software remove shop") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	f.untouched("a stack of a recipe")
}

func TestStackRemoveOfNothingLeftSucceeds(t *testing.T) {
	f := newRemoveFixture(t)
	useRouteList(t, "")
	if err := removeHook(f.hook); err != nil {
		t.Fatal(err)
	}
	f.plans = []control.StackRemovePlan{{Stack: "shop", Nothing: true, Blocked: []string{}}}
	if code, stdout, stderr := run(t, "stack", "remove", "shop"); code != 0 || !strings.Contains(stdout, "Nothing is left") || len(f.order) != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStackRemoveRefusesAStackOfARootlessEngine(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeService(t, fakeHandlers{control.StatusCommand: statusWith(nil, "web")})
	alice := serveFake(t, eps["alice"], fakeHandlers{control.StatusCommand: statusWith(nil, "private")})
	asRoot(t)
	for _, extra := range [][]string{nil, {"--engine", "rootless:alice"}} {
		code, _, stderr := run(t, append([]string{"stack", "remove", "private", "--confirm-stack", "private"}, extra...)...)
		if code != 2 || !strings.Contains(stderr, "system engine only") || alice.count(control.StackRemovePlanCommand) != 0 {
			t.Fatalf("%v: code %d, stderr %q", extra, code, stderr)
		}
	}
}

func TestPortsOfOtherEnginesKeepAPortOpen(t *testing.T) {
	at := control.PublishedPort{From: 8080, To: 8080, Protocol: "tcp"}
	e := engineStacks{engine: "rootless:alice", stacks: []control.StackInfo{{Name: "private", PublishedPorts: []control.PublishedPort{{From: 8000, To: 8100, Protocol: "tcp"}}},
		{Name: "other", PublishedPorts: []control.PublishedPort{{From: 8080, To: 8080, Protocol: "udp"}}}, {Name: "unclear", PortsUnknown: true}}}
	if got := e.using(at); len(got) != 2 || !strings.Contains(got[0], "private") || !strings.Contains(got[1], "unclear") {
		t.Fatalf("using = %v", got)
	}
	if got := (engineStacks{engine: "rootless:alice", err: errors.New("down")}).using(at); len(got) != 1 {
		t.Fatalf("an engine that cannot be asked: %v", got)
	}
}
