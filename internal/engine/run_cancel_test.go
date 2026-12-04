package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// cancelAt makes the first call of the step cancel the run of web. A cancelled step waits until its context ends
// and then fails with then, or the context's error when then is nil; a refused one goes on. It returns what
// Cancel answered.
func cancelAt(r *rig, at string, then error) func() error {
	var (
		once sync.Once
		mu   sync.Mutex
		cerr error
	)
	r.dep.hook = func(ctx context.Context, step string, _ stacks.Stack) error {
		first := false
		if step == at {
			once.Do(func() { first = true })
		}
		if !first {
			return nil
		}
		_, err := r.eng.Cancel("web")
		mu.Lock()
		cerr = err
		mu.Unlock()
		if err != nil {
			return nil
		}
		<-ctx.Done()
		if then != nil {
			return then
		}
		return ctx.Err()
	}
	return func() error {
		mu.Lock()
		defer mu.Unlock()
		return cerr
	}
}

// wantCancelled checks that the last run of web ended with result for the reason cancelled, in the record, the
// log and its one event.
func wantCancelled(t *testing.T, r *rig, events func() []Event, result string) StackState {
	t.Helper()
	st := r.stack("web")
	if st.LastRun == nil || st.LastRun.Result != result || !strings.HasPrefix(st.LastRun.Error, "cancelled: ") {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
	if text := r.runLog(st); !strings.Contains(text, "result "+result+" cancelled: ") {
		t.Fatalf("log lacks the reason:\n%s", text)
	}
	ev := events()
	i := slices.IndexFunc(ev, func(e Event) bool { return e.Run == st.LastRun.ID })
	if i < 0 || ev[i].Kind != result || ev[i].Cause != CauseCancelled || ev[i].Error != st.LastRun.Error {
		t.Fatalf("events = %+v", ev)
	}
	return st
}

func TestCancelTakesAWaitingRunOutOfTheLine(t *testing.T) {
	r := queueRig(t, Gap{Min: time.Minute}, "db", "web")
	events := r.withEvents()
	r.changeAll("db", "web")
	if _, err := r.eng.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "web waiting for the gap", func() bool { return r.clock.pending() == 1 })
	id, err := r.eng.Cancel("web")
	if err != nil || id == "" {
		t.Fatalf("cancel: %q, %v", id, err)
	}
	r.eng.Wait()
	st := wantCancelled(t, r, events, ResultFailed)
	if st.LastRun.ID != id || st.Deployed != commit(1) || st.FailedCommit != commit(2) || len(r.dep.stepsOf("web")) != 0 {
		t.Fatalf("web = %+v / %+v, steps %v", st, st.LastRun, r.dep.stepsOf("web"))
	}
	if _, err := r.eng.Cancel("web"); !errors.Is(err, ErrNoRun) {
		t.Fatalf("cancel after the end: %v", err)
	}
	if snap, _ := r.eng.Snapshot(); len(snap.Active) != 0 || len(snap.Runs) != 0 {
		t.Fatalf("active = %v, runs = %v", snap.Active, snap.Runs)
	}
}

func TestCancelInThePullFailsTheRunAndLeavesTheStack(t *testing.T) {
	r := rollbackRig(t, "web")
	events := r.withEvents()
	cancelled := cancelAt(r, "pull", nil)
	r.poll()
	if err := cancelled(); err != nil {
		t.Fatal(err)
	}
	st := wantCancelled(t, r, events, ResultFailed)
	wantSteps(t, r, "pull")
	if st.Deployed != commit(1) || st.FailedCommit != commit(2) || !strings.Contains(st.LastRun.Error, "nothing was stopped") ||
		len(r.copy.reverts) != 0 {
		t.Fatalf("web = %+v / %+v, reverts %+v", st, st.LastRun, r.copy.reverts)
	}
}

func TestCancelFromTheStopOnRollsBack(t *testing.T) {
	for name, tc := range map[string]struct {
		at    string
		then  error
		steps []string
	}{
		"stop":   {"stop", nil, []string{"pull", "stop", "stop", "up", "check"}},
		"backup": {"backup", nil, []string{"pull", "stop", "backup", "stop", "up", "check"}},
		"up":     {"up", nil, []string{"pull", "stop", "backup", "up", "stop", "restore " + backupID, "up", "check"}},
		// a red HTTP check cut short is no not-ready stack
		"check": {"check", errRed, []string{"pull", "stop", "backup", "up", "check", "stop", "restore " + backupID, "up", "check"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := rollbackRig(t, "web")
			events := r.withEvents()
			cancelled := cancelAt(r, tc.at, tc.then)
			r.poll()
			if err := cancelled(); err != nil {
				t.Fatal(err)
			}
			st := wantCancelled(t, r, events, ResultRolledBack)
			wantSteps(t, r, tc.steps...)
			if st.Deployed != commit(1001) || st.LastRun.RolledBackTo != commit(1001) || st.FailedCommit != commit(2) || st.Paused != nil {
				t.Fatalf("web = %+v / %+v", st, st.LastRun)
			}
			if rv := r.copy.reverts; len(rv) != 1 || !strings.Contains(rv[0].Reason, "was cancelled at the "+tc.at+" step") {
				t.Fatalf("reverts = %+v", rv)
			}
		})
	}
}

func TestCancelIsRefusedWhileTheRunRollsBack(t *testing.T) {
	r := rollbackRig(t, "web")
	events := r.withEvents()
	r.dep.fail("check", errBoom)
	cancelled := cancelAt(r, "restore "+backupID, nil)
	r.poll()
	if err := cancelled(); !errors.Is(err, ErrRollbackRunning) {
		t.Fatalf("cancel = %v", err)
	}
	wantRolledBack(t, r, commit(1001))
	if ev := events(); len(ev) != 1 || ev[0].Cause != "" {
		t.Fatalf("events = %+v", ev)
	}
}

func TestCancelIsRefusedForTheRollbackOfAnObservedUpdate(t *testing.T) {
	r := updateRig(t)
	r.update(step("1.0.0", "1.1.0"))
	r.resetSteps()
	cancelled := cancelAt(r, "stop", nil)
	if _, err := r.rollbackUpdate(commit(2001)); err != nil {
		t.Fatal(err)
	}
	if err := cancelled(); !errors.Is(err, ErrRollbackRunning) {
		t.Fatalf("cancel = %v", err)
	}
	if st := r.stack("web"); st.LastRun.Trigger != TriggerObserve || st.LastRun.Result != ResultRolledBack {
		t.Fatalf("web run = %+v", st.LastRun)
	}
}

func TestCancelWithoutARunIsRefused(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	if _, err := r.eng.Cancel("web"); !errors.Is(err, ErrNoRun) {
		t.Fatalf("idle: %v", err)
	}
	// work that holds the stack without a run is waited for, not cancelled
	err := r.eng.WithStack(context.Background(), "web", "backup", func(context.Context, stacks.Stack, string) error {
		_, err := r.eng.Cancel("web")
		return err
	})
	if !errors.Is(err, ErrNoRun) {
		t.Fatalf("claim: %v", err)
	}
}

func TestCancelEndsAnUpdateWithoutLockingItsVersion(t *testing.T) {
	r := updateRig(t)
	events := r.withEvents()
	cancelAt(r, "check", nil)
	res := r.update(step("1.0.0", "1.1.0"), step("1.1.0", "1.2.0"))
	if res[0].Result != ResultRolledBack || !strings.HasPrefix(res[0].Error, "cancelled: ") || res[1].Run != "" {
		t.Fatalf("results = %+v", res)
	}
	st := wantCancelled(t, r, events, ResultRolledBack)
	// the commit counts as failed, as after any failure, but the version may be taken again
	if st.FailedCommit != commit(2001) || len(st.FailedVersions) != 0 || r.env() != demoEnv || len(events()) != 1 {
		t.Fatalf("web = %+v, env %q, events %+v", st, r.env(), events())
	}
}

func TestCancelBetweenUpdateStepsEndsTheNextStepBeforeItBegins(t *testing.T) {
	r := updateRig(t)
	events := r.withEvents()
	var once sync.Once
	r.dep.hook = func(_ context.Context, step string, _ stacks.Stack) error {
		if step == "check" {
			once.Do(func() {
				if _, err := r.eng.Cancel("web"); err != nil {
					t.Error(err)
				}
			})
		}
		return nil
	}
	res := r.update(step("1.0.0", "1.1.0"), step("1.1.0", "1.2.0"))
	if res[0].Result != ResultSucceeded || res[1].Result != ResultFailed || res[1].Run == "" {
		t.Fatalf("results = %+v", res)
	}
	st := wantCancelled(t, r, events, ResultFailed)
	if st.Deployed != commit(2001) || st.FailedCommit != "" || r.copy.called("commit") != 1 ||
		!strings.Contains(st.LastRun.Error, "before it began") {
		t.Fatalf("web = %+v / %+v, commits %d", st, st.LastRun, r.copy.called("commit"))
	}
	if n := slices.Index(r.dep.stepsOf("web"), "pull"); n != 0 || slices.Contains(r.dep.stepsOf("web")[1:], "pull") {
		t.Fatalf("steps = %v", r.dep.stepsOf("web"))
	}
}

func TestPromotionAndReturnEventsNameTheirCause(t *testing.T) {
	t.Run("update timeout", func(t *testing.T) {
		r := updateRig(t)
		runOutOfTime(r, "check", nil)
		events := r.withEvents()
		r.update(step("1.0.0", "1.1.0"))
		if ev := events(); len(ev) != 1 || ev[0].Kind != ResultRolledBack || ev[0].Cause != CauseTimeout {
			t.Fatalf("events = %+v", ev)
		}
	})
	t.Run("promotion cancelled", func(t *testing.T) {
		r := promoteRig(t)
		events := r.withEvents()
		cancelAt(r, "up", nil)
		src := source("STAGE_APP=1.2.0\nCACHE_TAG=9.9.9\n")
		res, err := r.eng.Promote(context.Background(), "web", src, src.State.Deployed, registryCheck, nil)
		if err != nil || res.Result != ResultRolledBack {
			t.Fatalf("promote: %+v, %v", res, err)
		}
		wantCancelled(t, r, events, ResultRolledBack)
	})
	t.Run("return timeout", func(t *testing.T) {
		r, a, _, _ := returnRig(t)
		runOutOfTime(r, "check", nil)
		events := r.withEvents()
		if res, err := r.doReturn(a, DataKeep); err != nil || res.Result != ResultRolledBack {
			t.Fatalf("return: %+v, %v", res, err)
		}
		if ev := events(); len(ev) != 1 || ev[0].Cause != CauseTimeout {
			t.Fatalf("events = %+v", ev)
		}
	})
}
