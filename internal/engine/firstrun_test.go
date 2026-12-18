package engine

import (
	"context"
	"errors"
	"testing"
)

func TestAStackMarkedBeforeTheFirstPollWaitsForItsFirstRun(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web")
	if err := r.eng.MarkStopped([]string{"web"}, true); err != nil {
		t.Fatal(err)
	}
	// The mark is stored, so it holds for an engine that starts again, too.
	r.eng = r.start()
	if res := r.poll(); len(res.Started) != 0 || len(r.dep.got()) != 0 || r.stack("web").Stopped == nil {
		t.Fatalf("poll: %+v, calls %v, %+v", res, r.dep.got(), r.stack("web"))
	}
	if _, err := r.eng.FirstRun(ctx, "nope"); !errors.Is(err, ErrUnknownStack) {
		t.Fatalf("unknown: %v", err)
	}
	// Other work on the stack holds its slot: the run does not start and the stack stays stopped.
	release, err := r.eng.claim("web", "demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.eng.FirstRun(ctx, "web"); !errors.Is(err, ErrRunActive) || r.stack("web").Stopped == nil {
		t.Fatalf("busy: %v, %+v", err, r.stack("web"))
	}
	release()
	info, err := r.eng.FirstRun(ctx, "web")
	if err != nil || info.ID == "" {
		t.Fatalf("first run: %+v, %v", info, err)
	}
	r.eng.Wait()
	if st := r.stack("web"); st.Stopped != nil || st.Deployed != commit(1) {
		t.Fatalf("after the run: %+v", st)
	}
	if _, err := r.eng.FirstRun(ctx, "web"); !errors.Is(err, ErrRanBefore) {
		t.Fatalf("again: %v", err)
	}
}

func TestAStackWhoseFirstRunFailedCanStillHaveItsFirstRunWhenItIsStopped(t *testing.T) {
	r := newRig(t, "web")
	err := r.eng.update(func(s State) (State, error) {
		s = normalize(s)
		s.Stacks["web"] = StackState{Stopped: &Hold{Since: r.eng.cfg.Clock.Now()}, LastRun: &RunRecord{ID: "20260101T000000Z-00000001", Stack: "web", Commit: commit(1), Result: ResultFailed}}
		return s, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.eng.AwaitsFirstRun("web"); !errors.Is(err, ErrRanBefore) {
		t.Fatalf("an import takes a stack that ran: %v", err)
	}
	if _, err := r.eng.FirstRun(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	r.eng.Wait()
	if st := r.stack("web"); st.Stopped != nil || st.Deployed != commit(1) {
		t.Fatalf("after the run: %+v", st)
	}
}
