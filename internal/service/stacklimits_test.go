package service_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func (h *harness) setLimits(maxStacks, maxNew int) control.StackLimitsResult {
	h.t.Helper()
	var res control.StackLimitsResult
	if err := h.call(control.StackLimitsSetCommand, control.StackLimitsSetArgs{MaxStacks: &maxStacks, MaxNew: &maxNew}, &res); err != nil {
		h.t.Fatal(err)
	}
	return res
}

func (h *harness) showLimits(a control.StackLimitsShowArgs) control.StackLimitsResult {
	h.t.Helper()
	var res control.StackLimitsResult
	if err := h.call(control.StackLimitsShowCommand, a, &res); err != nil {
		h.t.Fatal(err)
	}
	return res
}

func (h *harness) heldSource() control.HeldSource {
	h.t.Helper()
	var res control.HeldStacksResult
	if err := h.call(control.HeldStacksCommand, nil, &res); err != nil || len(res.Sources) != 1 {
		h.t.Fatalf("held = %+v, %v", res, err)
	}
	return res.Sources[0]
}

func (h *harness) awaitHeld(n int) control.StatusResult {
	h.t.Helper()
	return h.waitStatus("held stacks", func(st control.StatusResult) bool {
		if len(st.Engine.Sources) != 1 {
			return false
		}
		held := st.Engine.Sources[0].Held
		return n == 0 && held == nil || held != nil && held.Count == n
	})
}

func stackFiles(names ...string) map[string]string {
	files := map[string]string{}
	for _, n := range names {
		files[n+"/compose.yaml"] = webCompose
		files[n+"/.env"] = "WEB_VERSION=1.0.0\n"
	}
	return files
}

func (h *harness) commitStacks(dir string, names ...string) {
	h.t.Helper()
	writeTree(h.t, dir, stackFiles(names...))
	gitIn(h.t, dir, "add", "-A")
	gitIn(h.t, dir, "commit", "-q", "-m", "more")
}

// heldHarness has a source of three stacks that were confirmed at its binding, and three later ones held back by
// both limits, four stacks and two new at once.
func heldHarness(t *testing.T) (*harness, control.StatusResult) {
	t.Helper()
	h := realGitService(t, withDocker(&fakeDocker{}))
	h.setLimits(4, 2)
	dir := localRepo(t, stackFiles("a", "b", "c"))
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	h.commitStacks(dir, "x", "y", "z")
	h.setLimits(4, 2) // wakes the poll
	return h, h.awaitHeld(3)
}

func TestStatusShowsHeldStacksApartFromTheKnownOnes(t *testing.T) {
	h, st := heldHarness(t)
	if held := st.Engine.Sources[0].Held; !slices.Equal(held.Names, []string{"x", "y", "z"}) || !slices.Equal(held.Limits, []string{control.StackLimitStacks, control.StackLimitNew}) || held.ID == "" {
		t.Fatalf("held = %+v", held)
	}
	if len(st.Engine.Stacks) != 3 || *st.Engine.Limits != (control.StackLimits{MaxStacks: 4, MaxNew: 2}) {
		t.Fatalf("status = %+v", st.Engine)
	}
	var list control.StacksResult
	if err := h.call(control.StacksListCommand, nil, &list); err != nil || len(list.Stacks) != 3 {
		t.Fatalf("stack list = %+v, %v", list.Stacks, err)
	}
	var check control.StacksCheckResult
	if err := h.call(control.StacksCheckCommand, control.StacksCheckArgs{Stack: "x"}, &check); err != nil || len(check.Stacks) != 1 {
		t.Fatalf("check of a stack held back = %+v, %v", check, err)
	}
	wantCode(t, h.call(control.PauseCommand, control.HoldArgs{Stack: "x"}, nil), control.CodeStackHeld)
}

func TestLimitsShowWhatADecisionLeadsTo(t *testing.T) {
	h, _ := heldHarness(t)
	eight := 8
	if got := h.showLimits(control.StackLimitsShowArgs{MaxStacks: &eight}); got.Starts != 0 || got.Left != 3 {
		t.Fatalf("one limit raised = %+v", got)
	}
	if got := h.showLimits(control.StackLimitsShowArgs{MaxStacks: &eight, MaxNew: &eight}); got.Starts != 3 || got.Left != 0 || got.Known != 3 {
		t.Fatalf("both limits raised = %+v", got)
	}
	over := h.showLimits(control.StackLimitsShowArgs{Adding: 5}).Over
	if want := []control.StackLimitOver{{Limit: control.StackLimitStacks, Max: 4, Count: 8}, {Limit: control.StackLimitNew, Max: 2, Count: 5}}; !slices.Equal(over, want) {
		t.Fatalf("over = %+v", over)
	}
}

func TestAPersonLetsHeldStacksIn(t *testing.T) {
	h, _ := heldHarness(t)
	all := h.heldSource()
	one := control.AdmitStacksArgs{Source: all.Source, Stacks: []string{"y"}}
	var got control.AdmitStacksResult
	if err := h.call(control.AdmitStacksCommand, one, &got); err != nil || got.Admitted != 1 || got.Starts != 1 || got.Left != 2 {
		t.Fatalf("admitted = %+v, %v", got, err)
	}
	wantCode(t, h.call(control.AdmitStacksCommand, one, nil), control.CodeNotHeld)
	wantCode(t, h.call(control.AdmitStacksCommand, control.AdmitStacksArgs{Source: all.Source, Digest: all.Digest}, nil), control.CodeHeldChanged)
	h.awaitHeld(2)
	if got := h.setLimits(8, 8); got.Starts != 2 {
		t.Fatalf("raised = %+v", got)
	}
	if st := h.awaitHeld(0); len(st.Engine.Stacks) != 6 {
		t.Fatalf("stacks = %+v", st.Engine.Stacks)
	}
}

func TestAProjectTakenOverIsConfirmedOverALimit(t *testing.T) {
	h, into := moveSource(t, &fakeDocker{}, nil)
	h.setLimits(1, 1)
	h.commitStacks(into, "x", "y")
	h.setLimits(1, 1)
	h.awaitHeld(2)
	planned := h.move(project(t, "myapp", projectFiles()), into).PlannedFiles
	writeTree(t, filepath.Join(into, "myapp"), projectFiles())
	if _, err := h.commitFolder(into, "myapp", headOf(t, into), planned...); err != nil {
		t.Fatal(err)
	}
	st := h.waitStatus("the project taken over", func(st control.StatusResult) bool { return len(stacksNamed(st, "myapp")) == 1 })
	if len(stacksNamed(st, "x")) != 0 {
		t.Fatalf("a stack held back came in: %+v", st.Engine.Stacks)
	}
	h.awaitHeld(2)
}

// Only the stacks of the files that a commit confirms come in; every other commit is one that Git brings.
func TestACommitConfirmsOnlyTheStacksOfItsFiles(t *testing.T) {
	h, _ := heldHarness(t)
	dir := h.heldSource().Path
	writeTree(t, dir, stackFiles("box", "other"))
	commit := func(confirm bool, stack string) {
		t.Helper()
		a := control.SourceCommitArgs{Path: dir, Files: []string{stack + "/compose.yaml", stack + "/.env"}, Head: headOf(t, dir), ConfirmStacks: confirm}
		if err := h.call(control.SourceCommitCommand, a, nil); err != nil {
			t.Fatal(err)
		}
	}
	commit(true, "box")
	commit(false, "other")
	h.waitStatus("the confirmed stack", func(st control.StatusResult) bool { return len(stacksNamed(st, "box")) == 1 })
	if st := h.awaitHeld(4); len(st.Engine.Stacks) != 4 || len(stacksNamed(st, "other")) != 0 {
		t.Fatalf("stacks = %+v", st.Engine.Stacks)
	}
}

func TestStackLimitsAreCheckedAndKept(t *testing.T) {
	h := start(t)
	if got := h.showLimits(control.StackLimitsShowArgs{}); got.MaxStacks != 256 || got.MaxNew != 10 || got.Highest != engine.HighestLimit {
		t.Fatalf("defaults = %+v", got)
	}
	for _, bad := range []int{0, engine.HighestLimit + 1} {
		wantCode(t, h.call(control.StackLimitsSetCommand, control.StackLimitsSetArgs{MaxNew: &bad}, nil), control.CodeInvalid)
	}
	wantCode(t, h.call(control.StackLimitsSetCommand, control.StackLimitsSetArgs{}, nil), control.CodeInvalid)
	h.setLimits(engine.HighestLimit, 25)
	// A limit that is not named keeps its value.
	five := 5
	if err := h.call(control.StackLimitsSetCommand, control.StackLimitsSetArgs{MaxStacks: &five}, nil); err != nil {
		t.Fatal(err)
	}
	if got := h.showLimits(control.StackLimitsShowArgs{}); got.MaxStacks != 5 || got.MaxNew != 25 {
		t.Fatalf("limits = %+v", got)
	}
}

// The highest limit is of use only while a client can still read the status of that many stacks.
func TestTheStatusOfTheHighestLimitFitsIntoOneAnswer(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	image := control.FingerprintInfo{Service: "app", Image: "registry.example.test/demo/app:1.2.3", RepoDigest: "registry.example.test/demo/app@" + digest, ImageID: digest}
	st := control.StackStatus{Name: "customer-shop-0001", Source: "srv-services-stacks", Deployed: strings.Repeat("a", 40), LastRun: "succeeded",
		Findings: []control.FindingInfo{{Kind: "failed-commit", Detail: strings.Repeat("x", 200)}}, Images: []control.FingerprintInfo{image, image, image}}
	raw, err := json.Marshal(control.StatusResult{Engine: control.EngineStatus{Stacks: slices.Repeat([]control.StackStatus{st}, engine.HighestLimit)}})
	if err != nil || len(raw) > control.MaxStacksResponseBytes {
		t.Fatalf("status of %d bytes, %v", len(raw), err)
	}
}
