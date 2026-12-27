package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// limited gives the engine of the rig limits that a test changes with set, and restarts it.
func (r *rig) limited(l Limits, others ...*rig) (set func(Limits)) {
	r.t.Helper()
	cur := l
	a := &Admission{Limits: func() Limits { return cur }}
	rigs := append([]*rig{r}, others...)
	a.Engines = func() []*Engine {
		var out []*Engine
		for _, x := range rigs {
			out = append(out, x.eng)
		}
		return out
	}
	for _, x := range rigs {
		x.cfg.Admission = a
		x.eng = x.start()
	}
	return func(l Limits) { cur = l }
}

func (r *rig) add(prefix string, from, to int) {
	for i := from; i < to; i++ {
		writeStack(r.t, r.wc, fmt.Sprintf("%s-%03d", prefix, i))
	}
}

func (r *rig) held() *Held {
	r.t.Helper()
	s, err := r.eng.snapshot()
	if err != nil {
		r.t.Fatal(err)
	}
	return s.Held
}

// wantHeld checks how many stacks a poll started and how many it holds back for which limits.
func (r *rig) wantHeld(started, held int, limits ...string) {
	r.t.Helper()
	res := r.poll()
	h := r.held()
	switch {
	case len(res.Started) != started:
		r.t.Fatalf("started %d stacks, want %d", len(res.Started), started)
	case held == 0 && h != nil:
		r.t.Fatalf("held = %+v, want none", h)
	case held > 0 && (h == nil || h.Count != held || !slices.Equal(h.Limits, limits)):
		r.t.Fatalf("held = %+v, want %d for %v", h, held, limits)
	}
}

func TestLimitForNewStacksAtOnce(t *testing.T) {
	r := newRig(t)
	r.limited(Limits{Stacks: 100, New: 3})
	r.add("a", 0, 3)
	r.wantHeld(3, 0)
	r.add("b", 0, 4)
	r.wantHeld(0, 4, LimitNew)
	if _, ok, _ := r.eng.Stack("b-000"); ok {
		t.Fatal("a stack held back is known")
	}
	// The stacks held back count with the ones of a later poll.
	r.add("c", 0, 1)
	r.wantHeld(0, 5, LimitNew)
}

func TestLimitForAllStacks(t *testing.T) {
	r := newRig(t)
	r.limited(Limits{Stacks: 5, New: 100})
	r.add("a", 0, 3)
	r.wantHeld(3, 0)
	// New stacks in several polls, up to the limit and one beyond it.
	r.add("b", 0, 2)
	r.wantHeld(2, 0)
	r.add("c", 0, 1)
	r.wantHeld(0, 1, LimitStacks)
}

func TestBothLimitsAtOnceStartNothingAndKnownStacksGoOn(t *testing.T) {
	r := newRig(t)
	r.limited(Limits{Stacks: 5, New: 3})
	r.add("a", 0, 3)
	r.wantHeld(3, 0)
	r.add("b", 0, 4)
	r.copy.set(func(f *fakeCopy) {
		f.remote = commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"a-001"}
	})
	r.wantHeld(1, 4, LimitStacks, LimitNew)
	if st := r.stack("a-001"); st.Deployed != commit(2) {
		t.Fatalf("a known stack did not follow the commit: %+v", st)
	}
}

func TestManyNewStacksKeepTheKnownOnesAndABoundedRecord(t *testing.T) {
	r := newRig(t)
	r.cfg.Deployer = nil
	r.limited(Limits{Stacks: 500, New: 1000})
	r.add("a", 0, 20)
	r.wantHeld(0, 0)
	r.add("b", 0, 600)
	r.wantHeld(0, 600, LimitStacks)
	s, _ := r.eng.snapshot()
	if len(s.Stacks) != 20 || len(s.Held.Names) != maxHeldNames {
		t.Fatalf("%d known stacks, %d names", len(s.Stacks), len(s.Held.Names))
	}
}

func TestLimitsCountEverySource(t *testing.T) {
	a, b := newRig(t), newRig(t)
	a.limited(Limits{Stacks: 5, New: 4}, b)
	a.add("a", 0, 3)
	a.wantHeld(3, 0)
	b.add("b", 0, 3)
	b.wantHeld(0, 3, LimitStacks)
	// What another source holds back counts as new at once.
	a.add("c", 0, 2)
	a.wantHeld(0, 2, LimitNew)
}

func TestPollsOfTwoSourcesDoNotPassALimitTogether(t *testing.T) {
	a, b := newRig(t), newRig(t)
	a.limited(Limits{Stacks: 5, New: 100}, b)
	a.add("a", 0, 4)
	b.add("b", 0, 4)
	var wg sync.WaitGroup
	for _, r := range []*rig{a, b} {
		wg.Go(func() { r.poll() })
	}
	wg.Wait()
	if known, _ := (&Admission{Engines: a.cfg.Admission.Engines}).others(&Engine{}); known != 4 {
		t.Fatalf("%d stacks came in", known)
	}
}

func TestARenamedFolderOfAKnownStackIsNotNew(t *testing.T) {
	r := newRig(t)
	set := r.limited(Limits{Stacks: 100, New: 10})
	r.add("a", 0, 2)
	compose := filepath.Join(r.wc, "a-000", "compose.yaml")
	body, err := os.ReadFile(compose)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(compose, append([]byte("name: shop\n"), body...), 0o644); err != nil {
		t.Fatal(err)
	}
	r.wantHeld(2, 0)
	set(Limits{Stacks: 1, New: 1})
	// The stack keeps its name in a new folder.
	if err := os.Rename(filepath.Join(r.wc, "a-000"), filepath.Join(r.wc, "moved")); err != nil {
		t.Fatal(err)
	}
	// The other keeps its folder and gets a new name, which the engine reports instead of deploying it.
	if err := os.WriteFile(filepath.Join(r.wc, "a-001", "compose.yaml"), append([]byte("name: other\n"), body...), 0o644); err != nil {
		t.Fatal(err)
	}
	r.wantHeld(0, 0)
	if !hasFinding(r.stack("other"), FindingProjectRenamed) || r.stack("shop").Folder != "moved" {
		t.Fatalf("other = %+v, shop = %+v", r.stack("other"), r.stack("shop"))
	}
}

func TestHeldStacksSurviveARestartAndAreToldOnce(t *testing.T) {
	r := newRig(t)
	var told []Held
	r.cfg.Held = func(h Held) { told = append(told, h) }
	r.limited(Limits{Stacks: 100, New: 1})
	r.add("a", 0, 2)
	r.wantHeld(0, 2, LimitNew)
	was := r.held()
	r.eng.Close()
	r.eng = r.start()
	r.add("b", 0, 1)
	r.wantHeld(0, 3, LimitNew)
	if h := r.held(); h.ID != was.ID || !h.Since.Equal(was.Since) {
		t.Fatalf("the record changed its identity: %+v, was %+v", h, was)
	}
	if len(told) != 1 || told[0].ID != was.ID || told[0].Count != 2 {
		t.Fatalf("told = %+v", told)
	}
	// The end of it needs no decision: the stacks left the repository again.
	for _, n := range []string{"a-000", "a-001", "b-000"} {
		if err := os.RemoveAll(filepath.Join(r.wc, n)); err != nil {
			t.Fatal(err)
		}
	}
	r.wantHeld(0, 0)
	r.add("c", 0, 2)
	r.wantHeld(0, 2, LimitNew)
	if len(told) != 2 || told[1].ID == was.ID {
		t.Fatalf("told = %+v", told)
	}
}

func TestARaisedLimitLetsTheStacksInAtTheNextPoll(t *testing.T) {
	r := newRig(t)
	set := r.limited(Limits{Stacks: 4, New: 2})
	r.add("a", 0, 5)
	r.wantHeld(0, 5, LimitStacks, LimitNew)
	list, err := r.eng.HeldStacks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		limits       Limits
		starts, held int
	}{{Limits{Stacks: 5, New: 2}, 0, 5}, {Limits{Stacks: 5, New: 5}, 5, 0}} {
		if starts, held := c.limits.Forecast(0, []HeldList{*list}); starts != c.starts || held != c.held {
			t.Fatalf("forecast of %+v = %d starts, %d held", c.limits, starts, held)
		}
		set(c.limits)
		if c.held > 0 {
			r.wantHeld(0, c.held, LimitNew)
		} else {
			r.wantHeld(c.starts, 0)
		}
	}
}

func TestAdmitLetsOnlyTheNamedStacksIn(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.limited(Limits{Stacks: 100, New: 3})
	r.add("a", 0, 5)
	r.wantHeld(0, 5, LimitNew)
	if _, err := r.eng.Admit(ctx, Admit{Names: []string{"a-000", "unknown"}}); !errors.Is(err, ErrNotHeld) {
		t.Fatalf("unknown name: %v", err)
	}
	got, err := r.eng.Admit(ctx, Admit{Names: []string{"a-000", "a-004"}})
	if err != nil || got.Starts != 2 || got.Left != 3 {
		t.Fatalf("admitted = %+v, %v", got, err)
	}
	// The decision stands after a restart, and the three that are left do not slip below the limit.
	r.eng.Close()
	r.eng = r.start()
	r.wantHeld(2, 3, LimitNew)
	r.wantHeld(0, 3, LimitNew)
	// So does a deployment by hand of one more.
	if _, err := r.eng.Trigger(ctx, "a-001"); err != nil {
		t.Fatal(err)
	}
	r.eng.Wait()
	r.wantHeld(0, 2, LimitNew)
}

func TestAdmitOfAllStacksNeedsTheListThatWasRead(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.limited(Limits{Stacks: 1, New: 1})
	r.add("a", 0, 3)
	if err := os.WriteFile(filepath.Join(r.wc, "a-002", "compose.yaml"), []byte("services: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.wantHeld(0, 3, LimitStacks, LimitNew)
	list, err := r.eng.HeldStacks(ctx)
	if err != nil || len(list.Stacks) != 3 || list.Starts() != 2 || list.Stacks[2].Blocked != FindingUnreadable {
		t.Fatalf("list = %+v, %v", list, err)
	}
	r.add("b", 0, 1)
	if _, err := r.eng.Admit(ctx, Admit{Digest: list.Digest}); !errors.Is(err, ErrHeldChanged) {
		t.Fatalf("a changed list: %v", err)
	}
	if list, err = r.eng.HeldStacks(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := r.eng.Admit(ctx, Admit{Digest: list.Digest}); err != nil || got.Starts != 3 || got.Left != 0 {
		t.Fatalf("admitted = %+v, %v", got, err)
	}
	r.wantHeld(3, 0)
}

func TestConfirmedStacksMayLieOverALimitAndLaterOnesNot(t *testing.T) {
	r := newRig(t)
	r.limited(Limits{Stacks: 2, New: 2})
	r.add("a", 0, 5)
	list, err := stacks.Load(r.wc)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.eng.Confirm(list...); err != nil {
		t.Fatal(err)
	}
	r.wantHeld(5, 0)
	r.add("b", 0, 1)
	r.wantHeld(0, 1, LimitStacks)
}

func TestNothingElseMakesAStackHeldBackKnown(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.limited(Limits{Stacks: 100, New: 1})
	r.add("a", 0, 2)
	r.wantHeld(0, 2, LimitNew)
	if err := r.eng.RecordUpdates("a-000", sampleCheck); err != nil {
		t.Fatal(err)
	}
	recordErr := r.eng.RecordWindow("a-000", WindowResult{At: r.clock.Now(), Result: WindowUpdated})
	if recordErr != nil {
		t.Fatal(recordErr)
	}
	if _, err := r.eng.SetPause(ctx, "a-000", true); !errors.Is(err, ErrHeld) {
		t.Fatalf("pause: %v", err)
	}
	if _, err := r.eng.Update(ctx, "a-000", []VersionStep{{Variable: "APP_VERSION", From: "1.0.0", To: "1.1.0"}}); !errors.Is(err, ErrNotDeployed) {
		t.Fatalf("update: %v", err)
	}
	r.wantHeld(0, 2, LimitNew)
	// A stop by hand keeps the stack down, and the other one stays held back.
	if err := r.eng.StackAction(ctx, "a-000", ActionStop); err != nil {
		t.Fatal(err)
	}
	r.wantHeld(0, 1, LimitNew)
}

func TestStateOfTheLastReleaseKeepsItsStacksOverALimit(t *testing.T) {
	r := newRig(t)
	r.add("a", 0, 4)
	body := `{"schema":5,"head":"` + commit(1) + `","stacks":{`
	for i := range 4 {
		if i > 0 {
			body += ","
		}
		body += fmt.Sprintf(`"a-%03d":{"deployed":"%s"}`, i, commit(1))
	}
	if err := os.MkdirAll(filepath.Join(r.state, engineDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.state, engineDir, stateFile), []byte(body+"}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.limited(Limits{Stacks: 2, New: 1})
	r.wantHeld(0, 0)
	r.add("b", 0, 1)
	r.wantHeld(0, 1, LimitStacks)
	if st := r.stack("a-003"); st.Deployed != commit(1) || st.Removed {
		t.Fatalf("a known stack changed: %+v", st)
	}
}

func TestValidateHeld(t *testing.T) {
	good := Held{ID: "20260102T030405Z-0123abcd", Since: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Count: 2, Names: []string{"a"}, Limits: []string{LimitNew}}
	if err := validateHeld(&good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Held){
		"no id":      func(h *Held) { h.ID = "" },
		"no stacks":  func(h *Held) { h.Count = 0 },
		"no limit":   func(h *Held) { h.Limits = nil },
		"a limit":    func(h *Held) { h.Limits = []string{"other"} },
		"more names": func(h *Held) { h.Names = []string{"a", "b", "c"} },
		"a name":     func(h *Held) { h.Names = []string{""} },
	} {
		bad := *good.clone()
		change(&bad)
		if validateHeld(&bad) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
