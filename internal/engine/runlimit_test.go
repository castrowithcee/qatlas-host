package engine

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// runOutOfTime lets the given step wait until the run's own time limit ends it once; the others pass at once.
// The limit also bounds the rollback that follows, so it must stay long enough for a loaded machine.
func runOutOfTime(r *rig, at string, then error) {
	r.cfg.RunTimeout = time.Second
	var once sync.Once
	r.dep.hook = func(ctx context.Context, step string, _ stacks.Stack) error {
		first := false
		if step == at {
			once.Do(func() { first = true }) // the check of the rollback must pass
		}
		if !first {
			return nil
		}
		<-ctx.Done()
		if then != nil {
			return then
		}
		return ctx.Err()
	}
}

func TestRunOutOfTimeRollsBackWithTheReasonTimeout(t *testing.T) {
	r := rollbackRig(t, "web")
	runOutOfTime(r, "backup", nil)
	events := r.withEvents()
	r.poll()

	st := r.stack("web")
	if st.LastRun.Result != ResultRolledBack || st.Deployed != commit(1001) || st.LastRun.RolledBackTo != commit(1001) ||
		!strings.HasPrefix(st.LastRun.Error, "timeout: the run exceeded its time limit of 1s") || !strings.Contains(st.LastRun.Error, "backup:") {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
	if text := r.runLog(st); !strings.Contains(text, "timeout: the run exceeded") {
		t.Fatalf("log lacks the reason:\n%s", text)
	}
	if ev := events(); len(ev) != 1 || ev[0].Kind != ResultRolledBack || ev[0].Cause != CauseTimeout || !strings.HasPrefix(ev[0].Error, "timeout:") {
		t.Fatalf("events = %+v", ev)
	}
}

func TestRunOutOfTimeInTheContainerCheckRollsBack(t *testing.T) {
	r := rollbackRig(t, "web")
	runOutOfTime(r, "check", nil)
	events := r.withEvents()
	r.poll()
	if st := r.stack("web"); st.LastRun.Result != ResultRolledBack || !strings.HasPrefix(st.LastRun.Error, "timeout:") {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
	if ev := events(); len(ev) != 1 || ev[0].Cause != CauseTimeout {
		t.Fatalf("events = %+v", ev)
	}
}

func TestRunWithOnlyTheReadinessOpenEndsNotReadyNotTimeout(t *testing.T) {
	r := rollbackRig(t, "web")
	runOutOfTime(r, "check", errRed)
	events := r.withEvents()
	r.poll()
	if st := r.stack("web"); st.LastRun.Result != ResultNotReady || strings.Contains(st.LastRun.Error, "timeout:") {
		t.Fatalf("web = %+v / %+v", st, st.LastRun)
	}
	if ev := events(); len(ev) != 1 || ev[0].Kind != ResultNotReady || ev[0].Cause != "" {
		t.Fatalf("events = %+v", ev)
	}
}

func TestRunTimeLimitComesFromTheSettings(t *testing.T) {
	newRun := func(rules *stacks.Rules) *run {
		return &run{e: &Engine{cfg: Config{RunTimeout: time.Minute}}, st: stacks.Stack{Rules: rules}}
	}
	rules := &stacks.Rules{Update: stacks.Update{RunLimit: 2 * time.Hour}}
	if got := newRun(rules).timeLimit(); got != 2*time.Hour {
		t.Errorf("own limit: %v", got)
	}
	rules.Check.HTTP = &stacks.HTTPCheck{ReadyWithin: 8 * time.Minute}
	if got := newRun(rules).timeLimit(); got != 2*time.Hour+8*time.Minute {
		t.Errorf("own limit with ready_within: %v", got)
	}
}
