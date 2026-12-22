package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestAnUpdateOfAnOrderThatNoLongerStandsBeginsNoFurtherStep(t *testing.T) {
	r := updateRig(t)
	stands := true
	r.dep.hook = func(_ context.Context, step string, _ stacks.Stack) error {
		stands = stands && step != "pull"
		return nil
	}
	ctx := OrderedBy(context.Background(), "example", func() bool { return stands })
	res, err := r.eng.Update(ctx, "web", []VersionStep{step("1.0.0", "1.2.0"), step("1.2.0", "2.3.0")})
	if err != nil || res[0].Result != ResultSucceeded || res[1].Run != "" || res[1].Result != "" || len(r.copy.commits) != 1 {
		t.Fatalf("results = %+v, %v, commits %d", res, err, len(r.copy.commits))
	}
}

func TestAnUpdateOfAnOrderThatEndsInTheQueueDoesNotBegin(t *testing.T) {
	r := queueRig(t, Gap{Min: 30 * time.Second}, "web")
	r.update(step("1.0.0", "1.1.0"))
	end := r.clock.Now().Add(20 * time.Second)
	done := make(chan []StepResult)
	go func() {
		res, err := r.eng.Update(OrderedBy(context.Background(), "example", func() bool { return r.clock.Now().Before(end) }), "web", []VersionStep{step("1.1.0", "1.2.0")})
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	eventually(t, "the step waiting for the gap", func() bool { return r.clock.pending() == 1 })
	r.clock.Advance(30 * time.Second)
	if res := <-done; res[0].Run != "" || res[0].Error != "" || r.stack("web").Deployed != commit(2001) {
		t.Fatalf("results = %+v, web %+v", res, r.stack("web"))
	}
}

func TestARestartOfAnOrderThatNoLongerStandsDoesNotBegin(t *testing.T) {
	r := updateRig(t)
	ran := false
	r.dep.hook = func(context.Context, string, stacks.Stack) error { ran = true; return nil }
	stands := false
	ctx := OrderedBy(context.Background(), "example", func() bool { return stands })
	if err := r.eng.StackAction(ctx, "web", ActionRestart); !errors.Is(err, ErrOrderEnded) || ran {
		t.Fatalf("%v, ran %v", err, ran)
	}
	stands = true
	if err := r.eng.StackAction(ctx, "web", ActionRestart); err != nil {
		t.Fatal(err)
	}
}

func TestAnOrderIsAskedAboutOnceMoreWhenItsTurnCame(t *testing.T) {
	r := updateRig(t)
	asked := 0
	ctx := OrderedBy(context.Background(), "example", func() bool { asked++; return asked == 1 })
	res, err := r.eng.Update(ctx, "web", []VersionStep{step("1.0.0", "1.2.0")})
	if err != nil || asked != 2 || res[0].Run != "" || res[0].Result != "" || len(r.copy.commits) != 0 {
		t.Fatalf("results = %+v, %v, asked %d", res, err, asked)
	}
	if snap, _ := r.eng.Snapshot(); len(snap.Active) != 0 {
		t.Errorf("active = %v", snap.Active)
	}
}
