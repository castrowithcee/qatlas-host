package engine

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// withVersions is st with the image variables of set at their new values, as a pull of them sees the stack.
func withVersions(st stacks.Stack, set map[string]string) stacks.Stack {
	st.Images = slices.Clone(st.Images)
	for i, img := range st.Images {
		if v, ok := set[img.Var]; ok {
			st.Images[i].Value = v
		}
	}
	return st
}

func TestUpdateWithAnImageThatCannotBeLoadedFailsBeforeTheStop(t *testing.T) {
	r := updateRig(t)
	events := r.withEvents()
	var pulled []string
	r.dep.hook = func(_ context.Context, step string, st stacks.Stack) error {
		if step == "pull" {
			pulled = append(pulled, st.Images[0].Value+" with "+strconv.Itoa(len(r.copy.commits))+" commits")
		}
		return nil
	}
	r.dep.action = func(l *Log) { l.Printf("output:\nmanifest for registry.example.test/demo/app:1.1.0 not found") }
	r.dep.fail("pull", errors.New("docker compose pull failed: exit status 1"))
	res := r.update(step("1.0.0", "1.1.0"))
	want := "pull: docker compose pull failed: exit status 1; nothing was stopped, the stack keeps running unchanged; " +
		"a later attempt may take the version again"
	if len(res) != 1 || res[0].Result != ResultFailed || res[0].Error != want || res[0].Commit != commit(1) {
		t.Fatalf("results = %+v", res)
	}
	wantSteps(t, r, "pull")
	if !slices.Equal(pulled, []string{"1.1.0 with 0 commits"}) || len(r.copy.commits) != 0 || len(r.copy.pushed) != 0 ||
		len(r.dep.backedUp) != 0 || r.env() != demoEnv {
		t.Fatalf("pulled %v, commits %d, pushed %v, backups %v, env %q", pulled, len(r.copy.commits), r.copy.pushed, r.dep.backedUp, r.env())
	}
	checkFailedPullKeptTheStack(t, r, want, events())

	// the version is not locked: once it loads, the same step runs
	r.dep.hook = nil
	if res := r.update(step("1.0.0", "1.1.0")); len(res) != 1 || res[0].Result != ResultSucceeded {
		t.Fatalf("second attempt = %+v", res)
	}
}

// checkFailedPullKeptTheStack checks that a run whose pull failed with want sent one failed event and left
// the stack web as before: not locked, not observed, and the run log names the pull and its output but no
// step that touches the stack.
func checkFailedPullKeptTheStack(t *testing.T, r *rig, want string, ev []Event) {
	t.Helper()
	if len(ev) != 1 || ev[0].Kind != ResultFailed || ev[0].Error != want {
		t.Fatalf("events = %+v", ev)
	}
	st := r.stack("web")
	if st.Deployed != commit(1) || st.FailedCommit != "" || len(st.FailedVersions) != 0 || st.Observe != nil || st.LastRun.Result != ResultFailed {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
	text := r.runLog(st)
	for _, w := range []string{"step pull", "manifest for registry.example.test/demo/app:1.1.0 not found", "result failed " + want} {
		if !strings.Contains(text, w) {
			t.Fatalf("log lacks %q:\n%s", w, text)
		}
	}
	if strings.Contains(text, "step stop") || strings.Contains(text, "step backup") || strings.Contains(text, "step commit") {
		t.Fatalf("the stack was touched:\n%s", text)
	}
}

func TestReturnAndPromotePullEveryVariableOfTheirCommit(t *testing.T) {
	r := &run{change: &VersionStep{Variable: "A", From: "1", To: "2"}}
	if got := r.targetVersions(); len(got) != 1 || got["A"] != "2" {
		t.Fatalf("update step = %v", got)
	}
	r.back = &returnJob{changes: []VersionStep{{Variable: "A", To: "2"}, {Variable: "B", To: "3"}}}
	if got := r.targetVersions(); len(got) != 2 || got["A"] != "2" || got["B"] != "3" {
		t.Fatalf("return = %v", got)
	}
	if got := (&run{}).targetVersions(); got != nil {
		t.Fatalf("deploy = %v", got)
	}
}
