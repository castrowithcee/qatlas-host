package engine

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestStopMarksStackAndOnlyStartClearsIt(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	r.deployAll()

	if err := r.eng.StackAction(ctx, "web", ActionStop); err != nil {
		t.Fatal(err)
	}
	if st := r.stack("web"); st.Stopped == nil {
		t.Fatalf("no mark after stop: %+v", st)
	}
	if got := r.dep.stepsOf("web"); !slices.Equal(got, []string{"stop"}) {
		t.Fatalf("steps = %v", got)
	}

	// the mark survives a reload of the state
	r.eng = r.start()
	if r.stack("web").Stopped == nil {
		t.Fatal("mark lost after restart")
	}

	// a new commit starts no run and is reported, and the window refuses the stack
	r.copy.set(func(f *fakeCopy) {
		f.head, f.remote = commit(2), commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web"}
	})
	if res := r.poll(); len(res.Started) != 0 {
		t.Fatalf("poll started %v", res.Started)
	}
	st := r.stack("web")
	if !hasFinding(st, FindingStopped) || st.Pending != commit(2) || st.Deployed != commit(1) {
		t.Fatalf("after poll: %+v", st)
	}
	if v, err := r.eng.WindowEligibility("web"); err != nil || v.Allowed || !slices.Equal(v.Reasons, []string{BlockStopped}) {
		t.Fatalf("window = %+v, %v", v, err)
	}

	// restart is refused and runs nothing
	if err := r.eng.StackAction(ctx, "web", ActionRestart); !errors.Is(err, ErrStackStopped) {
		t.Fatalf("restart: %v", err)
	}
	if got := r.dep.stepsOf("web"); slices.Contains(got, "restart") {
		t.Fatalf("steps = %v", got)
	}

	// start clears the mark and checks; the next poll deploys the pending commit
	if err := r.eng.StackAction(ctx, "web", ActionStart); err != nil {
		t.Fatal(err)
	}
	if got := r.dep.stepsOf("web"); !slices.Equal(got[len(got)-2:], []string{"start", "check"}) {
		t.Fatalf("steps = %v", got)
	}
	if r.stack("web").Stopped != nil {
		t.Fatal("mark left after start")
	}
	if res := r.poll(); !slices.Equal(res.Started, []string{"web"}) {
		t.Fatalf("poll after start: %+v", res)
	}
}

func TestStackActionFailureKeepsStateAndRestartChecks(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	r.deployAll()

	r.dep.fail("stop", errors.New("stop failed"))
	if err := r.eng.StackAction(ctx, "web", ActionStop); err == nil {
		t.Fatal("stop failure not reported")
	}
	if r.stack("web").Stopped != nil {
		t.Fatal("mark set by a failed stop")
	}
	if err := r.eng.StackAction(ctx, "web", ActionRestart); err != nil {
		t.Fatal(err)
	}
	if got := r.dep.stepsOf("web"); !slices.Equal(got[len(got)-2:], []string{"restart", "check"}) {
		t.Fatalf("steps = %v", got)
	}
	if err := r.eng.StackAction(ctx, "nope", ActionStop); !errors.Is(err, ErrUnknownStack) {
		t.Fatalf("unknown: %v", err)
	}
	if err := r.eng.StackAction(ctx, "web", "reboot"); err == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestStoppedStackRefusesEveryRunUntilStarted(t *testing.T) {
	ctx := context.Background()
	r := updateRig(t)
	if err := r.eng.StackAction(ctx, "web", ActionStop); err != nil {
		t.Fatal(err)
	}
	r.dep.mu.Lock()
	r.dep.steps = nil
	r.dep.mu.Unlock()
	envBefore := r.env()

	if _, err := r.eng.Trigger(ctx, "web"); !errors.Is(err, ErrStackStopped) {
		t.Fatalf("trigger: %v", err)
	}
	if _, err := r.eng.Update(ctx, "web", []VersionStep{step("1.0.0", "1.0.1")}); !errors.Is(err, ErrStackStopped) {
		t.Fatalf("update: %v", err)
	}
	if got := r.dep.stepsOf("web"); len(got) != 0 {
		t.Fatalf("deployer called: %v", got)
	}
	if r.env() != envBefore {
		t.Fatal("a refused update changed the working copy")
	}

	if err := r.eng.StackAction(ctx, "web", ActionStart); err != nil {
		t.Fatal(err)
	}
	if _, err := r.eng.Trigger(ctx, "web"); err != nil {
		t.Fatalf("trigger after start: %v", err)
	}
	r.eng.Wait()
	if res := r.update(step("1.0.0", "1.0.1")); len(res) == 0 {
		t.Fatal("update after start did nothing")
	}
}

func TestStackActionCountsItsClaimOfTheSlot(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	r.deployAll()
	claims := func() uint64 {
		snap, err := r.eng.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		return snap.Claims["web"]
	}
	for _, a := range []string{ActionStop, ActionStart, ActionRestart} {
		before := claims()
		if err := r.eng.StackAction(ctx, "web", a); err != nil {
			t.Fatal(err)
		}
		if got := claims(); got != before+2 {
			t.Fatalf("%s: claims %d -> %d, want two more", a, before, got)
		}
	}
}

// creatingDeployer is a fakeDeployer that can create the containers a start misses.
type creatingDeployer struct {
	*fakeDeployer
	missing, gone bool
}

func (d *creatingDeployer) NetworkGone(context.Context, stacks.Stack, *Log) (bool, error) {
	return d.gone, nil
}

func (d *creatingDeployer) Recreate(ctx context.Context, st stacks.Stack, _ *Log) error {
	return d.do(ctx, "recreate", st)
}

func (d *creatingDeployer) MissingContainers(context.Context, stacks.Stack, *Log) (bool, error) {
	return d.missing, nil
}

func (d *creatingDeployer) Create(ctx context.Context, st stacks.Stack, _ *Log) error {
	return d.do(ctx, "create", st)
}

func TestStartCreatesMissingContainersOnlyFromTheDeployedState(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	r.deployAll()
	dep := &creatingDeployer{fakeDeployer: r.dep}
	r.cfg.Deployer = dep
	r.eng = r.start()
	stopStart := func() error {
		t.Helper()
		if err := r.eng.StackAction(ctx, "web", ActionStop); err != nil {
			t.Fatal(err)
		}
		return r.eng.StackAction(ctx, "web", ActionStart)
	}
	last := func() []string { s := r.dep.stepsOf("web"); return s[len(s)-2:] }

	if err := stopStart(); err != nil || !slices.Equal(last(), []string{"start", "check"}) {
		t.Fatalf("none missing: %v, %v", last(), err)
	}
	dep.missing = true
	if err := stopStart(); err != nil || !slices.Equal(last(), []string{"create", "check"}) {
		t.Fatalf("missing: %v, %v", last(), err)
	}
	if _, err := r.eng.FirstRun(ctx, "web"); !errors.Is(err, ErrRanBefore) {
		t.Fatalf("deploy of a started stack: %v", err)
	}

	r.copy.set(func(f *fakeCopy) {
		f.head, f.remote = commit(2), commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web"}
	})
	if err := stopStart(); !errors.Is(err, ErrStartNeedsDeploy) || !slices.Equal(last()[1:], []string{"stop"}) {
		t.Fatalf("changed: %v, %v", last(), err)
	}
	if r.stack("web").Stopped == nil {
		t.Fatal("a refused start cleared the mark")
	}
	// the way out is the deploy by a person
	if _, err := r.eng.FirstRun(ctx, "web"); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	r.eng.Wait()
}

func TestStartRecreatesContainersOnlyForAGoneNetworkAndWhenAllowed(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	r.deployAll()
	dep := &creatingDeployer{fakeDeployer: r.dep}
	r.cfg.Deployer = dep
	r.eng = r.start()
	stop := func() {
		t.Helper()
		if err := r.eng.StackAction(ctx, "web", ActionStop); err != nil {
			t.Fatal(err)
		}
	}
	last := func() []string { s := r.dep.stepsOf("web"); return s[len(s)-2:] }

	stop()
	if err := r.eng.StartRecreating(ctx, "web"); err != nil || !slices.Equal(last(), []string{"start", "check"}) {
		t.Fatalf("network present: %v, %v", last(), err)
	}
	dep.gone = true
	for _, missing := range []bool{false, true} {
		dep.missing = missing
		stop()
		if err := r.eng.StackAction(ctx, "web", ActionStart); !errors.Is(err, ErrStartRecreates) || last()[1] != "stop" {
			t.Fatalf("not allowed: %v, %v", last(), err)
		}
		if r.stack("web").Stopped == nil {
			t.Fatal("a refused start cleared the mark")
		}
		if err := r.eng.StartRecreating(ctx, "web"); err != nil || !slices.Equal(last(), []string{"recreate", "check"}) {
			t.Fatalf("allowed: %v, %v", last(), err)
		}
		if r.stack("web").Stopped != nil {
			t.Fatal("the start kept the mark")
		}
	}

	dep.missing = false
	stop()
	r.copy.set(func(f *fakeCopy) {
		f.head, f.remote = commit(2), commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web"}
	})
	if err := r.eng.StartRecreating(ctx, "web"); !errors.Is(err, ErrStartNeedsDeploy) || last()[1] != "stop" {
		t.Fatalf("changed since: %v, %v", last(), err)
	}
	if _, err := r.eng.FirstRun(ctx, "web"); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	r.eng.Wait()
}

func TestADeployByAPersonBringsUpAStackStoppedOutsideThatAStartCannot(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	r.deployAll()
	r.cfg.Deployer = &creatingDeployer{fakeDeployer: r.dep, missing: true}
	r.eng = r.start()
	markOutside(t, r, "web", true)
	r.copy.set(func(f *fakeCopy) {
		f.head, f.remote = commit(2), commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web"}
	})
	if err := r.eng.StackAction(ctx, "web", ActionStart); !errors.Is(err, ErrStartNeedsDeploy) {
		t.Fatalf("start: %v", err)
	}
	release, err := r.eng.claim("web", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.eng.FirstRun(ctx, "web"); !errors.Is(err, ErrRunActive) || r.stack("web").Outside == nil {
		t.Fatalf("deploy beside a run: %v, outside %+v", err, r.stack("web").Outside)
	}
	release()
	if _, err := r.eng.FirstRun(ctx, "web"); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	r.eng.Wait()
	if st := r.stack("web"); st.Down() || st.Outside != nil || st.Deployed != commit(2) {
		t.Fatalf("after the deploy: %+v", st)
	}
}
