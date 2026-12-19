package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// rolloutFake is a deploy service that holds groups of changes, commits them and runs the stacks as scripted:
// a stack runs twice as "active" before its run shows in 'runs'.
type rolloutFake struct {
	mu       sync.Mutex
	groups   map[string][]control.SourceChangeGroup // by folder id
	outcome  map[string]string                      // stack to the result of its run, or "none" or "stopped"
	pushFail map[string]bool                        // first file to a refused push
	commits  []control.SourceCommitArgs
	active   map[string]int // stack to the status readings that still show it active
	records  map[string]control.RunInfo
	consumed map[string]bool // commits whose run 'runs' showed
	heads    map[string]string
	seen     map[string]bool // commits a poll has seen
}

func newRolloutFake() *rolloutFake {
	return &rolloutFake{groups: map[string][]control.SourceChangeGroup{}, outcome: map[string]string{}, pushFail: map[string]bool{},
		active: map[string]int{}, records: map[string]control.RunInfo{}, consumed: map[string]bool{}, heads: map[string]string{}, seen: map[string]bool{}}
}

func readyGroup(state string, stacks []string, files ...string) control.SourceChangeGroup {
	g := control.SourceChangeGroup{Stacks: stacks, Ready: true, State: state}
	for _, f := range files {
		g.Files = append(g.Files, control.SourceChange{Path: f, Kind: "modified"})
	}
	return g
}

func (f *rolloutFake) folder(id string) string { return "/srv/" + id }

func (f *rolloutFake) handlers() fakeHandlers {
	return fakeHandlers{
		control.SourceChangesAllCommand: func(json.RawMessage) any {
			f.mu.Lock()
			defer f.mu.Unlock()
			var res control.SourceChangesAllResult
			for id, g := range f.groups {
				head := f.heads[id]
				if head == "" {
					head = exampleHead
				}
				res.Folders = append(res.Folders, control.SourceFolderChanges{ID: id, Path: f.folder(id), Head: head, Groups: append([]control.SourceChangeGroup{}, g...)})
			}
			slices.SortFunc(res.Folders, func(a, b control.SourceFolderChanges) int { return strings.Compare(a.ID, b.ID) })
			return res
		},
		control.SourceCommitCommand: f.commit,
		control.StatusCommand:       f.status,
		control.RunsCommand:         f.runs,
	}
}

func (f *rolloutFake) commit(raw json.RawMessage) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var a control.SourceCommitArgs
	_ = json.Unmarshal(raw, &a)
	f.commits = append(f.commits, a)
	if f.pushFail[a.Files[0]] {
		return control.NewError(control.CodePushRejected, "the remote refused the push: protected branch; nothing was committed")
	}
	id := strings.TrimPrefix(a.Path, "/srv/")
	c := fmt.Sprintf("%040x", len(f.commits))
	f.heads[id] = c
	for n, g := range f.groups[id] {
		if g.Files[0].Path != a.Files[0] {
			continue
		}
		f.groups[id] = slices.Delete(f.groups[id], n, n+1)
		for _, s := range g.Stacks {
			f.active[s] = 2
			result := f.outcome[s]
			if result == "" {
				result = engine.ResultSucceeded
			}
			f.records[s] = control.RunInfo{ID: "run-" + s, Stack: s, Commit: c, Result: result}
			if result == engine.ResultRolledBack {
				r := f.records[s]
				r.Error = "the check failed"
				f.records[s] = r
			}
		}
		break
	}
	return control.SourceCommitResult{Path: a.Path, Commit: c, Committed: a.Files}
}

func (f *rolloutFake) status(json.RawMessage) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var st control.StatusResult
	for id, head := range f.heads {
		st.Engine.Sources = append(st.Engine.Sources, control.SourceStatus{ID: id, Path: f.folder(id), Head: head, LastPoll: time.Now().Add(time.Hour)})
	}
	for s, rec := range f.records {
		stack := control.StackStatus{Name: s, Source: "stacks"}
		switch {
		case f.outcome[s] == "stopped":
			stack.Stopped = &control.HoldInfo{}
		case f.active[s] > 0:
			f.active[s]--
			stack.ActiveRun = rec.ID
		}
		st.Engine.Stacks = append(st.Engine.Stacks, stack)
	}
	return st
}

func (f *rolloutFake) runs(raw json.RawMessage) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var a control.RunsArgs
	_ = json.Unmarshal(raw, &a)
	rec, ok := f.records[a.Stack]
	if !ok || f.active[a.Stack] > 0 || f.outcome[a.Stack] == "stopped" {
		return control.RunsResult{Runs: []control.RunInfo{}}
	}
	f.consumed[rec.Commit] = true
	return control.RunsResult{Runs: []control.RunInfo{rec}}
}

func fastRollout(t *testing.T) {
	t.Helper()
	poll, start := rolloutPoll, rolloutStartLimit
	rolloutPoll, rolloutStartLimit = time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { rolloutPoll, rolloutStartLimit = poll, start })
}

type rolloutOut struct{ Groups []rolloutGroup }

func rollout(t *testing.T, args ...string) (int, rolloutOut, string) {
	t.Helper()
	code, stdout, stderr := run(t, append([]string{"source", "rollout", "--yes", "--output", "json"}, args...)...)
	var out rolloutOut
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("code %d, stdout %q, stderr %q: %v", code, stdout, stderr, err)
	}
	return code, out, stderr
}

func resultsOf(out rolloutOut) []string {
	var got []string
	for _, g := range out.Groups {
		got = append(got, strings.Join(g.Stacks, "+")+"="+g.Result)
	}
	return got
}

func TestSourceRolloutRollsBackTheMiddleGroupAndGoesOn(t *testing.T) {
	useFolderHost(t)
	fastRollout(t)
	f := newRolloutFake()
	f.groups["stacks"] = []control.SourceChangeGroup{readyGroup("", []string{"api"}, "api/.env"),
		readyGroup("", []string{"db"}, "db/.env"), readyGroup("", []string{"web"}, "web/.env")}
	f.outcome["db"] = engine.ResultRolledBack
	startFakeService(t, f.handlers())

	code, out, stderr := rollout(t, "--progress", "json", "stacks:api", "stacks:db", "stacks:web")
	if want := []string{"api=succeeded", "db=rolled back", "web=succeeded"}; code != 1 || !slices.Equal(resultsOf(out), want) {
		t.Fatalf("code %d, results %q, want %q", code, resultsOf(out), want)
	}
	if len(f.commits) != 3 || f.commits[1].Files[0] != "db/.env" || f.commits[0].Head != exampleHead {
		t.Fatalf("commits = %+v", f.commits)
	}
	// A group begins only after the run of the one before was read.
	if !f.consumed[out.Groups[0].Commit] || !f.consumed[out.Groups[1].Commit] {
		t.Errorf("consumed = %v", f.consumed)
	}
	if g := out.Groups[1]; g.Reason != "db: the check failed" || len(g.Runs) != 1 || g.Runs[0].Run != "run-db" || g.Commit == "" {
		t.Errorf("group = %+v", g)
	}
	if want := []string{rolloutChecking, rolloutCommitting, rolloutRunning, rolloutDone}; !slices.Equal(statesOf(t, stderr, 1), want) {
		t.Errorf("states = %q, want %q", statesOf(t, stderr, 1), want)
	}
}

func TestSourceRolloutPushFailureStopsOnlyItsFolder(t *testing.T) {
	useFolderHost(t)
	fastRollout(t)
	f := newRolloutFake()
	f.groups["stacks"] = []control.SourceChangeGroup{readyGroup("", []string{"api"}, "api/.env"), readyGroup("", []string{"web"}, "web/.env")}
	f.groups["other"] = []control.SourceChangeGroup{readyGroup("", []string{"app"}, "app/.env")}
	f.pushFail["api/.env"] = true
	startFakeService(t, f.handlers())

	code, out, _ := rollout(t, "stacks:api", "stacks:web", "other:app")
	if want := []string{"api=not started", "web=not started", "app=succeeded"}; code != 1 || !slices.Equal(resultsOf(out), want) {
		t.Fatalf("code %d, results %q, want %q", code, resultsOf(out), want)
	}
	if !strings.Contains(out.Groups[0].Reason, "protected branch") || !strings.Contains(out.Groups[1].Reason, "earlier group of /srv/stacks") {
		t.Errorf("reasons = %q, %q", out.Groups[0].Reason, out.Groups[1].Reason)
	}
	if len(f.commits) != 2 {
		t.Errorf("commits = %+v", f.commits)
	}
}

func TestSourceRolloutSkipsAGroupThatChangedAndOneThatIsNotReady(t *testing.T) {
	useFolderHost(t)
	fastRollout(t)
	f := newRolloutFake()
	held := readyGroup("", []string{"db"}, "db/.env")
	held.Ready, held.Reason, held.Detail = false, control.ChangesHeldRun, "the stack db has an active run"
	f.groups["stacks"] = []control.SourceChangeGroup{readyGroup(strings.Repeat("a", 64), []string{"api"}, "api/.env"), held,
		readyGroup("", []string{}, "README.md")}
	startFakeService(t, f.handlers())

	code, out, _ := rollout(t, "stacks:api@"+strings.Repeat("b", 64), "stacks:db", "stacks:gone", "stacks:")
	want := []string{"api=not started", "db=not started", "gone=not started", "=succeeded"}
	if code != 1 || !slices.Equal(resultsOf(out), want) {
		t.Fatalf("code %d, results %q, want %q", code, resultsOf(out), want)
	}
	if r := out.Groups[0].Reason; r != "changed since it was selected" || out.Groups[1].Reason != "the stack db has an active run" || out.Groups[2].Reason != r {
		t.Errorf("reasons = %q", []string{out.Groups[0].Reason, out.Groups[1].Reason, out.Groups[2].Reason})
	}
	if len(f.commits) != 1 || f.commits[0].Files[0] != "README.md" {
		t.Errorf("commits = %+v", f.commits)
	}
}

func TestSourceRolloutDoesNotHangWhenNoRunStarts(t *testing.T) {
	useFolderHost(t)
	fastRollout(t)
	f := newRolloutFake()
	f.groups["stacks"] = []control.SourceChangeGroup{readyGroup("", []string{"web"}, "web/.env"), readyGroup("", []string{"api"}, "api/.env")}
	f.outcome["web"] = "stopped"
	startFakeService(t, f.handlers())

	code, out, _ := rollout(t, "stacks:web", "stacks:api")
	if want := []string{"web=committed, no run", "api=succeeded"}; code != 1 || !slices.Equal(resultsOf(out), want) {
		t.Fatalf("code %d, results %q, want %q", code, resultsOf(out), want)
	}
	if r := out.Groups[0].Runs[0]; !strings.Contains(r.Reason, "stopped") || r.Run != "" {
		t.Errorf("run = %+v", r)
	}
}

func TestSourceRolloutGivesUpOnAStackThatNeverShowsARun(t *testing.T) {
	useFolderHost(t)
	fastRollout(t)
	f := newRolloutFake()
	f.groups["stacks"] = []control.SourceChangeGroup{readyGroup("", []string{"web"}, "web/.env")}
	h := f.handlers()
	// The service neither polls nor knows the stack.
	h[control.StatusCommand] = func(json.RawMessage) any { return control.StatusResult{} }
	h[control.RunsCommand] = func(json.RawMessage) any { return control.RunsResult{} }
	startFakeService(t, h)

	code, out, _ := rollout(t, "stacks:web")
	if code != 1 || out.Groups[0].Result != rolloutNoRun || !strings.Contains(out.Groups[0].Reason, "no run showed") {
		t.Fatalf("code %d, group %+v", code, out.Groups[0])
	}
}

func TestSourceRolloutTakesASharedGroupOnce(t *testing.T) {
	useFolderHost(t)
	fastRollout(t)
	f := newRolloutFake()
	f.groups["stacks"] = []control.SourceChangeGroup{readyGroup("", []string{"api", "web"}, "api/.env", "shared/common.env", "web/.env")}
	startFakeService(t, f.handlers())

	code, out, _ := rollout(t, "stacks:web", "/srv/stacks:api")
	if len(out.Groups) != 1 || code != 0 || out.Groups[0].Result != rolloutSucceeded || len(out.Groups[0].Runs) != 2 {
		t.Fatalf("code %d, groups %+v", code, out.Groups)
	}
	if len(f.commits) != 1 || len(f.commits[0].Files) != 3 || f.commits[0].Force {
		t.Errorf("commits = %+v", f.commits)
	}
}

func TestSourceRolloutRefusesBadArguments(t *testing.T) {
	useFolderHost(t)
	startFakeService(t, newRolloutFake().handlers())
	for _, arg := range []string{"stacks", ":web", "relative/dir:web", "stacks:web@xyz"} {
		if code, _, _ := run(t, "source", "rollout", "--yes", arg); code == 0 {
			t.Errorf("%q was accepted", arg)
		}
	}
	if code, _, _ := run(t, "source", "rollout", "--yes"); code == 0 {
		t.Error("no argument was accepted")
	}
	if code, _, _ := run(t, "source", "rollout", "nowhere:web", "--yes"); code == 0 {
		t.Error("an unknown folder was accepted")
	}
	if code, _, _ := run(t, "source", "rollout", "stacks:web"); code == 0 {
		t.Error("it ran without a terminal and without --yes")
	}
}

func TestSourceRolloutReachesEachEngineAndPrintsText(t *testing.T) {
	d := useFolderHost(t)
	fastRollout(t)
	eps := engineHost(t, d, "alice")
	state := strings.Repeat("c", 64)
	system, alice := newRolloutFake(), newRolloutFake()
	system.groups["stacks"] = []control.SourceChangeGroup{readyGroup(state, []string{"api"}, "api/.env")}
	alice.groups["home"] = []control.SourceChangeGroup{readyGroup("", []string{"demo"}, "demo/.env")}
	startFakeService(t, system.handlers())
	serveFake(t, eps["alice"], alice.handlers())

	code, stdout, stderr := run(t, "source", "rollout", "--yes", "stacks:api@"+state, "home:demo")
	for _, want := range []string{"GROUP.1.ENGINE", "GROUP.2.ENGINE", "rootless:alice", "GROUP.1.RUN.API.ID", "run-demo"} {
		if code != 0 || !strings.Contains(stdout, want) {
			t.Errorf("code %d, %q is missing in %q, stderr %q", code, want, stdout, stderr)
		}
	}
	if len(system.commits) != 1 || len(alice.commits) != 1 || !strings.Contains(stderr, "[2/2] done") {
		t.Errorf("commits %d and %d, stderr %q", len(system.commits), len(alice.commits), stderr)
	}
}

// statesOf lists the states of the progress lines of one group in the order they first show.
func statesOf(t *testing.T, stderr string, index int) []string {
	t.Helper()
	var states []string
	for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
		if !strings.HasPrefix(line, "{") {
			continue // the failure message after the last line
		}
		var p rolloutProgress
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			t.Fatalf("progress line %q: %v", line, err)
		}
		if p.Index == index && !slices.Contains(states, p.State) {
			states = append(states, p.State)
		}
	}
	return states
}

func TestNoRunIsASuccessOnlyWhenNothingHoldsTheStackBack(t *testing.T) {
	found := func(kind string) *control.StackStatus {
		return &control.StackStatus{Name: "web", Findings: []control.FindingInfo{{Kind: kind}}}
	}
	for st, want := range map[*control.StackStatus]string{
		{Name: "web"}: rolloutSucceeded, {Name: "web", Paused: &control.PauseInfo{}}: rolloutNoRun,
		found(engine.FindingTagRejected): rolloutSucceeded, found(engine.FindingDataDirMissing): rolloutNoRun,
	} {
		if got, reason := noRun(st); got != want || reason == "" {
			t.Errorf("%+v: %q, %q, want %q", st, got, reason, want)
		}
	}
	if got, _ := noRun(nil); got != rolloutNoRun {
		t.Errorf("an unknown stack = %q", got)
	}
}

func TestSourceRolloutInterruptedNamesWhatWaitedAndWhatNeverBegan(t *testing.T) {
	useFolderHost(t)
	fastRollout(t)
	f := newRolloutFake()
	f.groups["stacks"] = []control.SourceChangeGroup{readyGroup("", []string{"web"}, "web/.env"), readyGroup("", []string{"api"}, "api/.env")}
	startFakeService(t, f.handlers())
	ctx, cancel := context.WithCancel(t.Context())
	r := &rolloutRunner{ctx: ctx, state: &notRunning{}, halted: map[string]string{}, progress: func(p rolloutProgress) {
		if p.State == rolloutRunning {
			cancel()
		}
	}}
	first := r.group(0, rolloutEntry{id: "stacks", path: "/srv/stacks", stacks: []string{"web"}})
	second := r.group(1, rolloutEntry{id: "stacks", path: "/srv/stacks", stacks: []string{"api"}})
	if first.Result != rolloutInterrupted || first.Commit == "" || second.Result != rolloutNotStarted || len(f.commits) != 1 {
		t.Fatalf("first %+v, second %+v, commits %d", first, second, len(f.commits))
	}
}
