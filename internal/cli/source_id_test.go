package cli

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// idSourceList answers source.list with one source per path, the id being the given one.
func idSourceList(id string, paths ...string) fakeHandlers {
	return fakeHandlers{control.SourceListCommand: func(json.RawMessage) any {
		var res control.SourceListResult
		for _, p := range paths {
			res.Sources = append(res.Sources, control.SourceStatus{ID: id, Path: p})
		}
		return res
	}}
}

func idChangesHandlers(seen *string) fakeHandlers {
	return fakeHandlers{control.SourceChangesCommand: func(raw json.RawMessage) any {
		var a control.SourceChangesArgs
		_ = json.Unmarshal(raw, &a)
		*seen = a.Path
		return control.SourceChangesResult{Path: a.Path}
	}}
}

func mergeHandlers(a, b fakeHandlers) fakeHandlers {
	out := fakeHandlers{}
	for _, h := range []fakeHandlers{a, b} {
		for k, v := range h {
			out[k] = v
		}
	}
	return out
}

func TestSourceCommandTakesAnIdAndReachesItsEngine(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	var seen string
	system := startFakeService(t, withStatus(mergeHandlers(idSourceList("srv-system", "/srv/system"), idChangesHandlers(&seen)), []string{"/srv/system"}))
	alice := serveFake(t, eps["alice"], withStatus(mergeHandlers(idSourceList("srv-alice", "/srv/alice"), idChangesHandlers(&seen)), []string{"/srv/alice"}))

	if code, _, stderr := run(t, "source", "changes", "srv-alice"); code != 0 || seen != "/srv/alice" {
		t.Fatalf("code %d, path %q, stderr %q", code, seen, stderr)
	}
	if alice.count(control.SourceChangesCommand) != 1 || system.count(control.SourceChangesCommand) != 0 {
		t.Fatal("the id did not reach only the engine that holds it")
	}
	if code, _, stderr := run(t, "source", "changes", "/srv/system"); code != 0 || seen != "/srv/system" {
		t.Fatalf("path: code %d, path %q, stderr %q", code, seen, stderr)
	}
}

func TestSourceIdThatSeveralEnginesHoldNamesTheirPaths(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	var seen string
	startFakeService(t, mergeHandlers(idSourceList("opt-stacks", "/opt/stacks"), idChangesHandlers(&seen)))
	serveFake(t, eps["alice"], mergeHandlers(idSourceList("opt-stacks", "/home/alice/opt/stacks"), idChangesHandlers(&seen)))

	code, _, stderr := run(t, "source", "changes", "opt-stacks")
	if code != 2 || seen != "" || !strings.Contains(stderr, "/opt/stacks (system)") || !strings.Contains(stderr, "/home/alice/opt/stacks (rootless:alice)") {
		t.Fatalf("code %d, path %q, stderr %q", code, seen, stderr)
	}
	if code, _, stderr := run(t, "source", "changes", "opt-stacks", "--engine", "rootless:alice"); code != 0 || seen != "/home/alice/opt/stacks" {
		t.Fatalf("--engine: code %d, path %q, stderr %q", code, seen, stderr)
	}
}

func TestSourceUnknownIdIsAUsageError(t *testing.T) {
	var seen string
	startFakeService(t, mergeHandlers(idSourceList("srv-local", "/srv/local"), idChangesHandlers(&seen)))
	for ref, hint := range map[string]string{"nope": "qhost source list", "relative/dir": "absolute path"} {
		code, _, stderr := run(t, "source", "changes", ref)
		if code != 2 || seen != "" || !strings.Contains(stderr, hint) {
			t.Errorf("%s: code %d, path %q, stderr %q", ref, code, seen, stderr)
		}
	}
}

func TestSourceMoveIntoTakesAnId(t *testing.T) {
	useFolderHost(t)
	svc := startFakeService(t, mergeHandlers(moveHandlers(movePreview()), idSourceList("srv-stacks", moveInto)))
	code, stdout, stderr := run(t, "source", "move", moveProject, "--into", "srv-stacks", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"into":"`+moveInto+`"`) && !strings.Contains(stdout, `"into": "`+moveInto+`"`) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if svc.count(control.SourceMoveCommand) != 1 {
		t.Fatalf("source.move calls = %d", svc.count(control.SourceMoveCommand))
	}
}

func TestSourceMoveWithYesShowsOnlyBlocksAndWarnings(t *testing.T) {
	useFolderHost(t)
	res := movePreview()
	res.Warnings = []control.SourceMoveIssue{{Code: "downtime", Reason: "The containers are recreated.", Fix: "Plan for it."}}
	startFakeService(t, moveHandlers(res))
	useStdin(t, strings.NewReader(""))
	_, _, stderr := run(t, "source", "move", moveProject, "--into", moveInto, "--yes")
	if !strings.Contains(stderr, "warning downtime") || strings.Contains(stderr, "planned_file") || strings.Contains(stderr, "compose.yaml") {
		t.Fatalf("stderr %q", stderr)
	}
}

func multiStackHandlers() fakeHandlers {
	return fakeHandlers{
		control.StacksCheckCommand: func(raw json.RawMessage) any {
			var a control.StacksCheckArgs
			_ = json.Unmarshal(raw, &a)
			names := []string{a.Stack}
			if a.Stack == "" {
				names = []string{"a", "b", "c"}
			}
			res := control.StacksCheckResult{Dir: "/srv/x"}
			for _, n := range names {
				res.Stacks = append(res.Stacks, control.StackReport{Stack: n})
			}
			return res
		},
		control.StackSizeGetCommand: func(json.RawMessage) any { return control.StackSizeResult{} },
		control.UpdatesListCommand: func(raw json.RawMessage) any {
			var a control.UpdatesArgs
			_ = json.Unmarshal(raw, &a)
			if a.Stack == "" {
				return control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "a"}, {Name: "b"}, {Name: "c"}}}
			}
			return control.UpdatesResult{Stacks: []control.StackUpdates{{Name: a.Stack}}}
		},
	}
}

func TestCheckAndUpdatesTakeSeveralStacks(t *testing.T) {
	startFakeService(t, withStatus(multiStackHandlers(), []string{"/srv/x"}, "a", "b", "c"))
	code, stdout, stderr := run(t, "stack", "check", "a", "c", "--output", "json")
	var got struct {
		Stacks []struct{ Stack string } `json:"stacks"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); code != 0 || err != nil || len(got.Stacks) != 2 || got.Stacks[0].Stack != "a" || got.Stacks[1].Stack != "c" {
		t.Fatalf("check: code %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	code, stdout, stderr = run(t, "stack", "updates", "a", "b", "--output", "json")
	rows := rowsOf(t, stdout)
	if code != 0 || len(rows) != 2 || rowFor(rows, "a") == nil || rowFor(rows, "b") == nil || rowFor(rows, "c") != nil {
		t.Fatalf("updates: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, _ := run(t, "stack", "updates", "a", "b", "--suggest"); code != 2 {
		t.Fatalf("--suggest with two stacks: code %d, want 2", code)
	}
}

func TestCheckAndUpdatesRefuseStacksOfDifferentEngines(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	system := startFakeService(t, withStatus(multiStackHandlers(), []string{"/srv/system"}, "web"))
	alice := serveFake(t, eps["alice"], withStatus(multiStackHandlers(), []string{"/srv/alice"}, "demo"))
	for _, cmd := range []string{"check", "updates"} {
		code, _, stderr := run(t, "stack", cmd, "web", "demo")
		if code != 2 || !strings.Contains(stderr, "one call reaches one engine") {
			t.Errorf("%s: code %d, stderr %q", cmd, code, stderr)
		}
	}
	if system.count(control.StacksCheckCommand)+alice.count(control.StacksCheckCommand)+
		system.count(control.UpdatesListCommand)+alice.count(control.UpdatesListCommand) != 0 {
		t.Fatal("a refused call reached a service")
	}
}

func TestSourceAddWithYesShowsNoFullPreview(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		d := useFolderHost(t)
		d.useRootless(t)
		tree := newPermTree(t)
		startFakeService(t, addHandlers(localInspect(true)))
		in := io.Reader(strings.NewReader(""))
		if terminal {
			tty, err := os.CreateTemp(t.TempDir(), "tty")
			if err != nil {
				t.Fatal(err)
			}
			defer tty.Close()
			old := isTerminal
			isTerminal = func(f *os.File) bool { return f == tty }
			t.Cleanup(func() { isTerminal = old })
			in = tty
		}
		useStdin(t, in)
		code, _, stderr := run(t, "source", "add", tree.dir, "--yes")
		if code != 0 || strings.Contains(stderr, "Case local") || strings.Contains(stderr, "paths get the group") {
			t.Errorf("terminal %v: code %d, stderr %q", terminal, code, stderr)
		}
	}
}
