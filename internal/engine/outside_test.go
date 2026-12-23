package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// stateFormat5 is an engine state as the release that wrote format 5 left it: one stack stopped through qhost and one
// with a container stopped through it, both without any mark of a stop outside it.
const stateFormat5 = `{
  "schema": 5,
  "stacks": {
    "db": {
      "deployed": "0123456789abcdef0123456789abcdef01234567",
      "services": ["db", "job"],
      "stopped_containers": ["c1"],
      "failure": {"kind": "missing", "container": "job", "since": "2026-01-02T03:04:05Z", "cause": "oom"}
    },
    "web": {
      "deployed": "0123456789abcdef0123456789abcdef01234567",
      "stopped": {"since": "2026-01-02T03:04:05Z"}
    }
  }
}
`

func TestStateInFormat5IsReadAndKept(t *testing.T) {
	r := newRig(t, "web", "db")
	path := filepath.Join(r.state, engineDir, stateFile)
	formatnumtest.Seed(t, path, stateFormat5)

	web, db := r.stack("web"), r.stack("db")
	if web.Stopped == nil || web.Outside != nil || !errors.Is(web.downError(), ErrStackStopped) || errors.Is(web.downError(), ErrStoppedOutside) {
		t.Fatalf("web = %+v", web)
	}
	if db.Down() || db.Outside != nil || db.Failure == nil || !slices.Equal(db.StoppedContainers, []string{"c1"}) {
		t.Fatalf("db = %+v", db)
	}
	if err := CheckFormat(r.state); err != nil {
		t.Fatal(err)
	}
	formatnumtest.Unchanged(t, path, stateFormat5)
}

func TestTheFirstMarkInAStateOfFormat5KeepsAStopThroughQhost(t *testing.T) {
	r := newRig(t, "web", "db")
	path := filepath.Join(r.state, engineDir, stateFile)
	formatnumtest.Seed(t, path, stateFormat5)
	web := r.stack("web")
	markOutside(t, r, "db", false)
	b, err := os.ReadFile(path)
	if flat := strings.ReplaceAll(string(b), " ", ""); err != nil || !strings.Contains(flat, `"schema":6`) || !strings.Contains(flat, `"outside"`) {
		t.Fatalf("written state: %v\n%s", err, b)
	}
	if got := r.stack("web"); got.Stopped == nil || !got.Stopped.Since.Equal(web.Stopped.Since) {
		t.Fatalf("web = %+v", got)
	}
	if _, err := r.eng.Trigger(context.Background(), "web"); !errors.Is(err, ErrStackStopped) {
		t.Fatalf("trigger: %v", err)
	}
}

// markOutside marks the container c1 of service app as stopped outside qhost.
func markOutside(t *testing.T, r *rig, stack string, whole bool) {
	t.Helper()
	now := r.clock.Now().Add(time.Hour)
	stored, err := r.eng.RecordOutside(stack, now, &OutsideStop{Since: now, Whole: whole,
		Containers: []OutsideContainer{{ID: "c1", Service: "app", Name: stack + "-app-1", Since: now}}})
	if err != nil || !stored {
		t.Fatalf("mark: %v, %v", stored, err)
	}
}

func TestANewCommitDoesNotStartAStackStoppedOutside(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	markOutside(t, r, "web", true)

	// the mark survives a reload of the state
	r.eng = r.start()
	if o := r.stack("web").Outside; o == nil || !o.Whole || len(o.Containers) != 1 {
		t.Fatalf("mark after a restart = %+v", o)
	}
	r.copy.set(func(f *fakeCopy) {
		f.head, f.remote = commit(2), commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web"}
	})
	if res := r.poll(); len(res.Started) != 0 {
		t.Fatalf("a new commit started %v", res.Started)
	}
	st := r.stack("web")
	i := slices.IndexFunc(st.Findings, func(f Finding) bool { return f.Kind == FindingStopped })
	if i < 0 || !strings.Contains(st.Findings[i].Detail, "stopped outside qhost since ") || st.Pending != commit(2) {
		t.Fatalf("after poll: %+v", st)
	}

	// it is deployed once the stack is started, here outside qhost; the finding ends at once
	if stored, err := r.eng.RecordOutside("web", r.clock.Now().Add(2*time.Hour), nil); err != nil || !stored || hasFinding(r.stack("web"), FindingStopped) {
		t.Fatalf("stored %v, %v: %+v", stored, err, r.stack("web"))
	}
	if res := r.poll(); !slices.Equal(res.Started, []string{"web"}) {
		t.Fatalf("poll after the start: %+v", res)
	}
}

func TestNothingButAStartThroughQhostRunsAStackStoppedOutside(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	r.deployAll()
	markOutside(t, r, "web", true)
	if v, err := r.eng.WindowEligibility("web"); err != nil || v.Allowed || !slices.Equal(v.Reasons, []string{BlockStopped}) {
		t.Fatalf("window = %+v, %v", v, err)
	}
	_, update := r.eng.Update(ctx, "web", []VersionStep{step("1.0.0", "1.0.1")})
	_, trigger := r.eng.Trigger(ctx, "web")
	_, repair := r.eng.Repair(ctx, "web", Repair{Attempts: 1, Last: r.clock.Now()}, nil)
	for what, err := range map[string]error{"update": update, "trigger": trigger, "restart": r.eng.StackAction(ctx, "web", ActionRestart)} {
		if !errors.Is(err, ErrStoppedOutside) || !errors.Is(err, ErrStackStopped) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if !errors.Is(repair, ErrNotRepairable) {
		t.Errorf("repair: %v", repair)
	}
	if got := r.dep.stepsOf("web"); len(got) != 0 {
		t.Fatalf("steps = %v", got)
	}

	// a start through qhost is the way back
	if err := r.eng.StackAction(ctx, "web", ActionStart); err != nil {
		t.Fatal(err)
	}
	if st := r.stack("web"); st.Outside != nil || st.Down() {
		t.Fatalf("after start: %+v", st)
	}
}

func TestAPartStoppedOutsideDoesNotHoldRunsBackAndARunEndsTheMark(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	markOutside(t, r, "web", false)
	if v, err := r.eng.WindowEligibility("web"); err != nil || !v.Allowed {
		t.Fatalf("window = %+v, %v", v, err)
	}
	if err := r.eng.RecordMonitor("web", nil, []string{"app"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.eng.Trigger(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	r.eng.Wait()
	if st := r.stack("web"); st.Outside != nil || len(st.Services) != 0 {
		t.Fatalf("after a run: outside %+v, services %v", st.Outside, st.Services)
	}
}

func TestWhatQhostDoesItselfEndsTheMarkOfAStopOutside(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	if _, err := r.eng.RecordOutside("web", r.clock.Now().Add(time.Hour), &OutsideStop{Since: r.clock.Now(), Whole: true,
		Containers: []OutsideContainer{{ID: "c1", Since: r.clock.Now()}, {ID: "c2", Since: r.clock.Now()}}}); err != nil {
		t.Fatal(err)
	}
	// one container started through qhost: the rest stays stopped, the stack is no longer as a whole
	if err := r.eng.UpdateStoppedContainers("web", nil, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	if o := r.stack("web").Outside; o == nil || o.Whole || len(o.Containers) != 1 || o.Containers[0].ID != "c2" {
		t.Fatalf("after a container start: %+v", o)
	}
	if err := r.eng.StackAction(context.Background(), "web", ActionStop); err != nil {
		t.Fatal(err)
	}
	if st := r.stack("web"); st.Outside != nil || st.Stopped == nil {
		t.Fatalf("after a stop through qhost: %+v", st)
	}
	// a stop through qhost is never replaced by one outside it
	now := r.clock.Now().Add(time.Hour)
	if stored, err := r.eng.RecordOutside("web", now, &OutsideStop{Since: now, Containers: []OutsideContainer{{ID: "c2", Since: now}}}); stored || err != nil {
		t.Fatalf("stored %v, %v", stored, err)
	}
}

func TestAMarkFromAReadingThatWorkOverlappedIsNotStored(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	now := r.clock.Now()
	mark := &OutsideStop{Since: now, Containers: []OutsideContainer{{ID: "c1", Since: now}}}
	err := r.eng.WithStack(context.Background(), "web", "backup", func(context.Context, stacks.Stack, string) error {
		if stored, err := r.eng.RecordOutside("web", r.clock.Now(), mark); stored || err != nil {
			t.Errorf("during work: %v, %v", stored, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := r.eng.RecordOutside("web", now.Add(-time.Second), mark); stored || err != nil {
		t.Fatalf("for a reading from before the work: %v, %v", stored, err)
	}
	if stored, err := r.eng.RecordOutside("web", r.clock.Now().Add(time.Second), mark); !stored || err != nil {
		t.Fatalf("for a reading after it: %v, %v", stored, err)
	}
	for name, bad := range map[string]OutsideStop{
		"no time":       {Containers: mark.Containers},
		"no containers": {Since: now},
		"no identity":   {Since: now, Containers: []OutsideContainer{{Since: now}}},
		"too many":      {Since: now, Containers: slices.Repeat(mark.Containers, MaxMonitorServices+1)},
	} {
		if _, err := r.eng.RecordOutside("web", now.Add(time.Hour), &bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	c := r.eng.stackOrZero(t, "web")
	c.Outside.Containers[0].ID = "changed"
	if r.stack("web").Outside.Containers[0].ID != "c1" {
		t.Fatal("the returned state shares memory with the engine")
	}
}

func TestWorkedAtKnowsTheTimesOfTheWorkOnAStack(t *testing.T) {
	t0 := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	snap := Snapshot{Work: map[string][]Span{"web": {{Start: at(0), End: at(10)}, {Start: at(60)}}}}
	for s, want := range map[int]bool{-1: false, 0: true, 10: true, 12: true, 13: false, 59: false, 60: true, 9999: true} {
		if got := snap.WorkedAt("web", at(s), 2*time.Second); got != want {
			t.Errorf("at %d s: %v", s, got)
		}
	}
	if snap.WorkedAt("db", at(5), 0) {
		t.Error("the work of another stack counts")
	}
	// before the oldest span of a full list nothing is known, so it counts as work
	full := make([]Span, keepSpans)
	for i := range full {
		full[i] = Span{Start: at(100 * i), End: at(100*i + 1)}
	}
	if !(Snapshot{Work: map[string][]Span{"web": full}}).WorkedAt("web", at(-1), 0) {
		t.Error("a time before a full list does not count as work")
	}

	r := newRig(t, "web")
	for range keepSpans {
		_ = r.eng.WithStack(context.Background(), "web", "backup", func(context.Context, stacks.Stack, string) error { return nil })
	}
	r.deployAll()
	got, err := r.eng.Snapshot()
	if err != nil || len(got.Work["web"]) != keepSpans || got.Work["web"][keepSpans-1].End.IsZero() {
		t.Fatalf("spans = %+v, %v", got.Work["web"], err)
	}
}
