package engine

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// errRed is a check whose HTTP probe stayed red until its timeout.
var errRed = fmt.Errorf("check failed: http check failed: status 503, want 200: %w", ErrNotReady)

func TestRedHTTPCheckEndsNotReadyWithoutRollbackOrLock(t *testing.T) {
	r := rollbackRig(t, "web")
	events := r.withEvents()
	r.dep.fail("check", errRed)
	r.poll()

	wantSteps(t, r, "pull", "stop", "backup", "up", "check")
	st := r.stack("web")
	if st.LastRun.Result != ResultNotReady || st.Deployed != commit(2) || st.FailedCommit != "" || st.Paused != nil ||
		st.LastRun.RolledBackTo != "" || st.LastRun.Tag != "" || st.LastRun.Images != nil || st.LastRun.Error == "" {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
	if hasFinding(st, FindingFailedCommit) || len(st.FailedVersions) != 0 {
		t.Fatalf("findings = %+v, failed versions = %v", st.Findings, st.FailedVersions)
	}
	if ev := events(); len(ev) != 1 || ev[0].Kind != ResultNotReady || ev[0].Commit != commit(2) {
		t.Fatalf("events = %+v", ev)
	}
}

func TestNotReadyRunIsLoggedAndCountsAsRolledOut(t *testing.T) {
	r := rollbackRig(t, "web")
	r.dep.fail("check", errRed)
	r.poll()
	if text := r.runLog(r.stack("web")); !strings.Contains(text, "started, not ready") {
		t.Fatalf("log lacks the result:\n%s", text)
	}
	// The commit counts as rolled out: the next poll starts nothing.
	r.resetSteps()
	if res := r.poll(); len(res.Started) != 0 {
		t.Fatalf("poll started %+v", res.Started)
	}
}

func TestRedHTTPCheckSetsNoTagAndKeepsNoFingerprints(t *testing.T) {
	r := rollbackRig(t, "web")
	r.dep.prints = []ImageFingerprint{{Service: "web", ImageID: fpID}}
	r.dep.fail("check", errRed)
	r.poll()
	if st := r.stack("web"); st.LastRun.Result != ResultNotReady || st.LastRun.Tag != "" || st.LastRun.Images != nil || st.Images != nil {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
}

func TestContainerFailureStillRollsBackAtOnce(t *testing.T) {
	r := rollbackRig(t, "web")
	r.dep.fail("check", errBoom)
	r.poll()
	wantRolledBack(t, r, commit(1001))
}

func TestNotReadyUpdateStartsTheObservationAndLocksNothing(t *testing.T) {
	r := updateRig(t)
	r.dep.fail("check", errRed)
	res := r.update(step("1.0.0", "1.1.0"))
	st := r.stack("web")
	o := st.Observe
	if res[0].Result != ResultNotReady || o == nil || o.Run != res[0].Run || o.Commit != commit(2001) || o.Version != "1.1.0" {
		t.Fatalf("results = %+v, observation = %+v", res, o)
	}
	if st.Deployed != commit(2001) || len(st.FailedVersions) != 0 || len(r.copy.reverts) != 0 {
		t.Fatalf("web = %+v, reverts = %+v", st, r.copy.reverts)
	}
	wantSteps(t, r, "pull", "stop", "backup", "up", "check")
}

func TestNotReadyStopsAChainOfMajorSteps(t *testing.T) {
	r := updateRig(t)
	r.dep.fail("check", nil, errRed)
	res := r.update(step("1.0.0", "1.2.0"), step("1.2.0", "2.3.0"), step("2.3.0", "3.1.0"))
	if res[0].Result != ResultSucceeded || res[1].Result != ResultNotReady || res[2].Run != "" || res[2].Result != "" {
		t.Fatalf("results = %+v", res)
	}
	if st := r.stack("web"); st.Deployed != commit(2002) || len(r.copy.commits) != 2 || len(st.FailedVersions) != 0 {
		t.Fatalf("web = %+v, commits %d", st, len(r.copy.commits))
	}
}

func TestRedHTTPCheckSetsNoRunTag(t *testing.T) {
	r := tagRig(t)
	tags := len(r.copy.tags)
	if r.stack("web").DeployedTag == "" {
		t.Fatal("the first deploy set no tag")
	}
	r.dep.fail("check", errRed)
	r.poll()
	// The tag of the previous commit no longer marks what runs.
	if st := r.stack("web"); st.LastRun.Result != ResultNotReady || st.LastRun.Tag != "" || st.DeployedTag != "" || len(r.copy.tags) != tags {
		t.Fatalf("web = %+v / %+v, tags %d, before %d", st, st.LastRun, len(r.copy.tags), tags)
	}
}

func TestANotReadyUpdateCanBeReturnedAndANotReadyReturnIsPinned(t *testing.T) {
	r, _, _, _ := returnRig(t)
	r.dep.fail("check", errRed)
	res := r.update(VersionStep{Variable: "DB_VERSION", From: "5.1.0", To: "5.2.0"})
	if res[0].Result != ResultNotReady {
		t.Fatalf("update = %+v", res)
	}
	if _, err := r.eng.CheckReturn(context.Background(), "web", res[0].Run, DataKeep); err != nil {
		t.Fatalf("a not-ready update is not returnable: %v", err)
	}
	r.dep.fail("check", errRed)
	back, err := r.doReturn(res[0].Run, DataKeep)
	if err != nil || back.Result != ResultNotReady {
		t.Fatalf("return = %+v, %v", back, err)
	}
	if st := r.stack("web"); st.Pin == nil || st.LastRun.Trigger != TriggerReturn || len(r.copy.reverts) != 0 {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
}

func TestRunTimeLimitGrowsByReadyWithin(t *testing.T) {
	newRun := func(rules *stacks.Rules) *run {
		return &run{e: &Engine{cfg: Config{RunTimeout: time.Minute}}, st: stacks.Stack{Rules: rules}}
	}
	if got := newRun(nil).timeLimit(); got != time.Minute {
		t.Errorf("no rules: %v", got)
	}
	rules := &stacks.Rules{Check: stacks.Check{HTTP: &stacks.HTTPCheck{ReadyWithin: 8 * time.Minute}}}
	if got := newRun(rules).timeLimit(); got != 9*time.Minute {
		t.Errorf("http check: %v", got)
	}
}
