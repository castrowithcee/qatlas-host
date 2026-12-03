package engine

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// queueRig is newRig with every stack deployed at commit 1 and then an engine whose runs go through a new queue
// with the gap, so its first run begins at once.
func queueRig(t *testing.T, gap Gap, names ...string) *rig {
	t.Helper()
	r := newRig(t, names...)
	r.deployAll()
	r.eng.Close()
	r.cfg.Queue = NewQueue(gap, r.clock, nil)
	r.eng = r.start()
	return r
}

// changeAll makes commit 2, which changes every named stack, the fetched one.
func (r *rig) changeAll(names ...string) {
	r.copy.set(func(f *fakeCopy) {
		f.remote = commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = names
	})
}

// fakeProc is an invented proc folder with the pressure values of cpu, io and memory.
func fakeProc(t *testing.T, cpu, io, memory string) string {
	t.Helper()
	dir := t.TempDir()
	setPressure(t, dir, cpu, io, memory)
	return dir
}

func setPressure(t *testing.T, dir, cpu, io, memory string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "pressure"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]string{"cpu": cpu, "io": io, "memory": memory} {
		body := "some avg10=" + v + " avg60=1.00 avg300=1.00 total=12345\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n"
		if err := os.WriteFile(filepath.Join(dir, "pressure", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// trace records the steps of the deployer in their order.
func (r *rig) trace() func() []string {
	var mu sync.Mutex
	var seen []string
	r.dep.mu.Lock()
	r.dep.trace = func(s string) {
		mu.Lock()
		seen = append(seen, s)
		mu.Unlock()
	}
	r.dep.mu.Unlock()
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

func TestCommitOverTwoStacksRunsOneAfterAnotherAndWaitsForTheCheck(t *testing.T) {
	r := queueRig(t, Gap{}, "db", "web")
	r.changeAll("db", "web")
	steps := r.trace()
	// the check of db stands for an HTTP check that is not answered yet
	inCheck, release := make(chan struct{}), make(chan struct{})
	r.dep.hook = func(ctx context.Context, step string, st stacks.Stack) error {
		if st.Name == "db" && step == "check" {
			close(inCheck)
			<-release
		}
		return nil
	}
	res, err := r.eng.Poll(context.Background())
	if err != nil || !slices.Equal(res.Started, []string{"db", "web"}) {
		t.Fatalf("poll = %+v, %v", res, err)
	}
	<-inCheck
	time.Sleep(20 * time.Millisecond)
	if got := r.dep.stepsOf("web"); len(got) != 0 {
		t.Fatalf("web began while db was in its check: %v", got)
	}
	close(release)
	r.eng.Wait()
	all := steps()
	last := slices.Index(all, "db:check")
	if first := slices.IndexFunc(all, func(s string) bool { return strings.HasPrefix(s, "web:") }); first < last || last < 0 {
		t.Fatalf("steps = %v", all)
	}
	if r.stack("web").Deployed != commit(2) || r.stack("db").Deployed != commit(2) {
		t.Fatalf("deployed db %s, web %s", r.stack("db").Deployed, r.stack("web").Deployed)
	}
	if log := r.runLog(r.stack("web")); !strings.Contains(log, "waited 0s for the run before") {
		t.Fatalf("web log:\n%s", log)
	}
}

func TestNextRunWaitsForTheGapAndTheLoadToCalmDown(t *testing.T) {
	proc := fakeProc(t, "45.00", "3.00", "0.00")
	r := queueRig(t, Gap{Min: 30 * time.Second, Max: 15 * time.Minute, Busy: procBusy(proc)}, "db", "web")
	r.changeAll("db", "web")
	if _, err := r.eng.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "db done and web waiting for the gap", func() bool { return r.stack("db").Deployed == commit(2) && r.clock.pending() == 1 })
	r.clock.Advance(30 * time.Second)
	// the gap is over, the load is not: web looks again after ten seconds
	eventually(t, "web waiting for the load", func() bool { return r.clock.pending() == 1 })
	if got := r.dep.stepsOf("web"); len(got) != 0 {
		t.Fatalf("web began on a busy host: %v", got)
	}
	setPressure(t, proc, "4.00", "3.00", "0.00")
	r.clock.Advance(10 * time.Second)
	r.eng.Wait()
	web := r.stack("web")
	if web.Deployed != commit(2) || !web.LastRun.Started.Equal(r.clock.Now()) {
		t.Fatalf("web = %+v, run %+v", web, web.LastRun)
	}
	// "the run before" heads the reasons only when web was started before db ended
	want := "the gap after the run before, the host load (cpu pressure 45%)\n"
	if log := r.runLog(web); !strings.Contains(log, " info waited 40s for ") || !strings.Contains(log, want) || strings.Contains(log, "busy host") {
		t.Fatalf("web log:\n%s", log)
	}
}

func TestLongestWaitBeginsTheNextRunOnABusyHost(t *testing.T) {
	proc := fakeProc(t, "80.00", "60.00", "12.00")
	r := queueRig(t, Gap{Min: 30 * time.Second, Max: 2 * time.Minute, Busy: procBusy(proc)}, "db", "web")
	r.changeAll("db", "web")
	start := r.clock.Now()
	if _, err := r.eng.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	for r.stack("web").Deployed != commit(2) {
		eventually(t, "web waiting", func() bool { return r.clock.pending() == 1 || r.stack("web").Deployed == commit(2) })
		if r.clock.Now().Sub(start) > 3*time.Minute {
			t.Fatalf("web still waits at %s", r.clock.Now())
		}
		r.clock.Advance(10 * time.Second)
	}
	r.eng.Wait()
	if log := r.runLog(r.stack("web")); !strings.Contains(log, "waited 2m0s") ||
		!strings.Contains(log, "the longest wait of 2m0s after the run before is over, so the run begins on a busy host "+
			"(cpu pressure 80%, io pressure 60%, memory pressure 12%)") {
		t.Fatalf("web log:\n%s", log)
	}
}

func TestRunWaitingForItsTurnLetsTheRunBeforeRevertAndFollowsIt(t *testing.T) {
	r := queueRig(t, Gap{}, "app", "db")
	r.changeAll("app", "db")
	r.dep.fail("check", errBoom)
	if _, err := r.eng.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.eng.Wait()
	app, db := r.stack("app"), r.stack("db")
	if app.LastRun.Result != ResultRolledBack || app.Deployed != commit(1001) {
		t.Fatalf("app = %+v, run %+v", app, app.LastRun)
	}
	// db waited without its hold, so the revert of app went through; db runs at the revert commit
	if db.LastRun.Result != ResultSucceeded || db.Deployed != commit(1001) || db.LastRun.Commit != commit(1001) {
		t.Fatalf("db = %+v, run %+v", db, db.LastRun)
	}
	if log := r.runLog(db); !strings.Contains(log, "the working copy moved from "+commit(2)+" to "+commit(1001)) {
		t.Fatalf("db log:\n%s", log)
	}
}

func TestUpdateStepWaitsForTheGapAndBeginsNotOnceToldToStop(t *testing.T) {
	r := queueRig(t, Gap{Min: 30 * time.Second}, "db", "web")
	if _, err := r.eng.Trigger(context.Background(), "db"); err != nil {
		t.Fatal(err)
	}
	r.eng.Wait()
	done := make(chan []StepResult)
	go func() {
		res, err := r.eng.Update(context.Background(), "web", []VersionStep{step("1.0.0", "1.1.0")})
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	eventually(t, "the step waiting for the gap", func() bool { return r.clock.pending() == 1 })
	if got := r.dep.stepsOf("web"); len(got) != 0 {
		t.Fatalf("the step began within the gap: %v", got)
	}
	r.clock.Advance(30 * time.Second)
	res := <-done
	if res[0].Result != ResultSucceeded {
		t.Fatalf("results = %+v", res)
	}
	if log := r.runLog(r.stack("web")); !strings.Contains(log, "waited 30s for the gap after the run before") {
		t.Fatalf("web log:\n%s", log)
	}

	// the end of the window comes while the next step waits: it does not begin
	end := r.clock.Now().Add(20 * time.Second)
	go func() {
		res, err := r.eng.UpdateWhile(context.Background(), "web", []VersionStep{step("1.1.0", "1.2.0")},
			func() bool { return r.clock.Now().Before(end) })
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	eventually(t, "the step waiting for the gap", func() bool { return r.clock.pending() == 1 })
	r.clock.Advance(30 * time.Second)
	if res := <-done; res[0].Run != "" || res[0].Error != "" {
		t.Fatalf("results = %+v", res)
	}
	if snap, _ := r.eng.Snapshot(); len(snap.Active) != 0 || r.stack("web").Deployed != commit(2001) {
		t.Fatalf("active %v, web %+v", snap.Active, r.stack("web"))
	}
}

func TestRollbackOfAnObservedUpdateDoesNotWait(t *testing.T) {
	r := queueRig(t, Gap{Min: 30 * time.Second}, "web")
	r.update(step("1.0.0", "1.1.0"))
	// right after the update, within the gap
	done := make(chan error)
	go func() {
		_, err := r.rollbackUpdate(commit(2001))
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the rollback waits for the gap")
	}
	if st := r.stack("web"); st.LastRun.Trigger != TriggerObserve || st.LastRun.Result != ResultRolledBack {
		t.Fatalf("web run = %+v", st.LastRun)
	}
}

func TestEngineClosingDropsAWaitingRunWithoutARecord(t *testing.T) {
	r := queueRig(t, Gap{Min: time.Minute}, "db", "web")
	r.changeAll("db", "web")
	if _, err := r.eng.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "web waiting for the gap", func() bool { return r.clock.pending() == 1 })
	r.eng.Close()
	web := r.stack("web")
	if web.LastRun == nil || web.LastRun.Commit != commit(1) || web.FailedCommit != "" {
		t.Fatalf("web = %+v, run %+v", web, web.LastRun)
	}
	if snap, _ := r.eng.Snapshot(); len(snap.Active) != 0 || len(snap.Runs) != 0 {
		t.Fatalf("active = %v, runs = %v", snap.Active, snap.Runs)
	}
}

func TestEngineClosingDropsAWaitingUpdateStepWithoutARun(t *testing.T) {
	r := queueRig(t, Gap{Min: time.Minute}, "db", "web")
	if _, err := r.eng.Trigger(context.Background(), "db"); err != nil {
		t.Fatal(err)
	}
	r.eng.Wait()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = r.eng.Update(context.Background(), "web", []VersionStep{step("1.0.0", "1.1.0")})
	}()
	eventually(t, "the step waiting for the gap", func() bool { return r.clock.pending() == 1 })
	r.eng.Close()
	<-done
	if snap, _ := r.eng.Snapshot(); len(snap.Active) != 0 || len(snap.Runs) != 0 {
		t.Fatalf("active = %v, runs = %v", snap.Active, snap.Runs)
	}
}

func TestSnapshotNamesNoRunWhileAnUpdateStepWaitsOrBetweenSteps(t *testing.T) {
	r := queueRig(t, Gap{Min: 30 * time.Second}, "db", "web")
	if _, err := r.eng.Trigger(context.Background(), "db"); err != nil {
		t.Fatal(err)
	}
	r.eng.Wait()
	done := make(chan []StepResult)
	go func() {
		res, err := r.eng.Update(context.Background(), "web", []VersionStep{step("1.0.0", "1.1.0"), step("1.1.0", "1.2.0")})
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	// waiting for the first step's turn, then for the second's after the first has ended
	for i := range 2 {
		eventually(t, "the step waiting for the gap", func() bool { return r.clock.pending() == 1 })
		snap, _ := r.eng.Snapshot()
		if snap.Runs["web"] != "" || snap.Active["web"] != "update" {
			t.Fatalf("wait %d: runs %v, active %v", i, snap.Runs, snap.Active)
		}
		r.clock.Advance(30 * time.Second)
		if i == 0 {
			eventually(t, "the second step queued", func() bool {
				s, _ := r.eng.Snapshot()
				return s.Runs["web"] == "" && r.stack("web").Deployed == commit(2001) && r.clock.pending() == 1
			})
		}
	}
	if res := <-done; res[0].Result != ResultSucceeded || res[1].Result != ResultSucceeded {
		t.Fatalf("results = %+v", res)
	}
}
