package hostchange

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const restoreAlpha = "demo-set alpha old"

// notRestored applies a change with a deadline whose second command and immediate take-back both fail.
func notRestored(t *testing.T) (*fixture, *[]order, Result) {
	t.Helper()
	f := newFixture(t, false)
	orders := withOrders(f, 10*time.Minute, nil)
	f.w.failOn = "demo-set alpha-copy 'it'\\''s new'"
	f.runner.CancelRevert = func(context.Context, string) error {
		t.Error("the order was cancelled")
		return nil
	}
	exec := &failRestore{Executor: f.runner.Exec, fail: restoreAlpha, on: true}
	f.runner.Exec = exec
	res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f, orders, res
}

type failRestore struct {
	Executor
	fail string
	on   bool
}

func (e *failRestore) Run(ctx context.Context, c Command) ([]byte, error) {
	if e.on && c.Display() == e.fail {
		return nil, errors.New("exit status 1")
	}
	return e.Executor.Run(ctx, c)
}

// secondAttempt checks what holds until the deadline and then runs the attempt that is due, which fails when stillFails.
func secondAttempt(t *testing.T, stillFails bool) (*fixture, string, Entry) {
	t.Helper()
	f, orders, res := notRestored(t)
	id := res.Entry.ID
	if res.Entry.Result != ResultFailed || !res.Entry.NotRestored || res.NotRestored.ID != id || len(*orders) != 2 || (*orders)[1].stands ||
		!res.Entry.RevertOpen() || !strings.Contains(res.Entry.NotRestoredNote(), "not taken back: it is tried once more at ") {
		t.Fatalf("%+v orders %+v", res.Entry, *orders)
	}
	if _, err := f.runner.Confirm(id, nil); !errors.Is(err, ErrNotRestored) {
		t.Errorf("confirm: %v", err)
	}
	if _, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil); err == nil || !strings.Contains(err.Error(), id) {
		t.Errorf("apply again: %v", err)
	}
	f.runner.Exec.(*failRestore).on = stillFails
	f.clock = res.Entry.RevertAt
	undone, err := f.runner.RevertDue(context.Background(), id)
	if err != nil || (undone.Entry.Result == ResultApplied) == stillFails {
		t.Fatalf("%+v %v", undone.Entry, err)
	}
	if _, err := f.runner.RevertDue(context.Background(), id); !errors.Is(err, ErrNoOpenRevert) {
		t.Errorf("a third attempt: %v", err)
	}
	e, err := f.journal.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return f, id, e
}

func TestSecondAttemptRestoresThePreviousState(t *testing.T) {
	f, _, e := secondAttempt(t, false)
	if e.NotRestored || e.RevertOpen() || e.UndoneBy == "" || f.w.values["alpha"] != "old" {
		t.Fatalf("%+v values %v", e, f.w.values)
	}
}

func TestNoThirdAttemptFollowsAFailedSecondOne(t *testing.T) {
	f, id, e := secondAttempt(t, true)
	if !e.NotRestored || e.RevertOpen() || e.UndoneBy != "" || !strings.Contains(e.NotRestoredNote(), "no further attempt follows") {
		t.Fatalf("%+v", e)
	}
	if _, err := f.runner.Confirm(id, nil); !errors.Is(err, ErrNotRestored) {
		t.Errorf("confirm after the second attempt: %v", err)
	}
	// By hand it can still be taken back.
	f.runner.Exec.(*failRestore).on = false
	if byHand, err := f.runner.Undo(context.Background(), id); err != nil || byHand.Entry.Result != ResultApplied || f.w.values["alpha"] != "old" {
		t.Errorf("undo after the second attempt: %+v %v", byHand.Entry, err)
	}
}

func TestChangeThatIsNotRestoredIsUndoneByHandBeforeTheDeadline(t *testing.T) {
	f, _, res := notRestored(t)
	id := res.Entry.ID
	// The undo fails too: the change stays open for the second attempt and the report names it.
	failed, err := f.runner.Undo(context.Background(), id)
	if err != nil || failed.Entry.Result == ResultApplied || failed.NotRestored.ID != id {
		t.Fatalf("%+v %v", failed, err)
	}
	f.runner.Exec.(*failRestore).on = false
	if byHand, err := f.runner.Undo(context.Background(), id); err != nil || byHand.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", byHand.Entry, err)
	}
	f.clock = res.Entry.RevertAt
	if _, err := f.runner.RevertDue(context.Background(), id); !errors.Is(err, ErrNoOpenRevert) || f.w.values["alpha"] != "old" {
		t.Errorf("after the undo: %v, values %v", err, f.w.values)
	}
}

func TestChangeOfWhichNoStepStoodLeavesNoOrder(t *testing.T) {
	f := newFixture(t, false)
	withOrders(f, 10*time.Minute, nil)
	f.w.failOn = "demo-set alpha new"
	f.runner.Exec = &failRestore{Executor: f.runner.Exec, fail: restoreAlpha, on: true}
	var cancelled []string
	f.runner.CancelRevert = func(_ context.Context, id string) error {
		cancelled = append(cancelled, id)
		return nil
	}
	res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err != nil || res.Entry.Result != ResultFailed || res.Entry.NotRestored || !res.Entry.RevertAt.IsZero() || len(cancelled) != 1 {
		t.Fatalf("%+v cancelled %v, %v", res.Entry, cancelled, err)
	}
}
