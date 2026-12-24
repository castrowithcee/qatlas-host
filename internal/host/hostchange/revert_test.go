package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

type order struct {
	id     string
	at     time.Time
	stands bool
}

// withOrders lets the runner of the fixture order a revert and records each order; fail makes ordering fail.
func withOrders(f *fixture, after time.Duration, fail error) *[]order {
	var orders []order
	f.runner.RevertAfter = after
	f.runner.OrderRevert = func(_ context.Context, id string, at time.Time, stands bool) error {
		orders = append(orders, order{id, at, stands})
		return fail
	}
	return &orders
}

func TestRevertIsOrderedBeforeTheFirstCommandAndCountsFromTheEnd(t *testing.T) {
	f := newFixture(t, false)
	orders := withOrders(f, 10*time.Minute, nil)
	order := f.runner.OrderRevert
	var calls []int
	f.runner.OrderRevert = func(ctx context.Context, id string, at time.Time, stands bool) error {
		if calls = append(calls, len(f.w.calls)); len(calls) == 1 {
			f.clock = f.clock.Add(time.Hour) // the change takes long
		}
		return order(ctx, id, at, stands)
	}
	res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	if !slices.Equal(calls, []int{0, 2}) || (*orders)[0].id != res.Entry.ID || (*orders)[1].id != res.Entry.ID {
		t.Fatalf("orders %+v after %v commands for entry %s", *orders, calls, res.Entry.ID)
	}
	if (*orders)[0].stands || !(*orders)[1].stands {
		t.Errorf("the order says that the change stands before it does, or not after it: %+v", *orders)
	}
	at := (*orders)[1].at
	if at.Before(res.Entry.Time.Add(time.Hour+10*time.Minute)) || at.Nanosecond() != 0 || at.Location() != time.UTC {
		t.Errorf("deadline %v for a change at %v", at, res.Entry.Time)
	}
	stored, err := f.journal.Get(res.Entry.ID)
	if err != nil || !stored.RevertAt.Equal(at) || !stored.RevertOpen() {
		t.Fatalf("journal entry %+v, %v", stored, err)
	}
}

func TestNoOrderIsLeftOfAFailedChange(t *testing.T) {
	failing := newFixture(t, false)
	failing.w.failOn = "demo-set alpha-copy 'it'\\''s new'"
	for name, f := range map[string]*fixture{"failed check": newFixture(t, true), "failed command": failing} {
		orders := withOrders(f, 10*time.Minute, nil)
		var cancelled []string
		f.runner.CancelRevert = func(_ context.Context, id string) error {
			if e, err := f.journal.Get(id); err != nil || e.Result == ResultPending {
				t.Errorf("%s: the order went before the entry was complete: %+v %v", name, e, err)
			}
			cancelled = append(cancelled, id)
			return nil
		}
		res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
		if err != nil || res.Entry.Result == ResultApplied || len(*orders) != 1 || !res.Entry.RevertAt.IsZero() || !slices.Equal(cancelled, []string{res.Entry.ID}) {
			t.Errorf("%s: result %q, orders %+v, cancelled %v, %v", name, res.Entry.Result, *orders, cancelled, err)
		}
	}
}

func TestFailedOrderRunsNothing(t *testing.T) {
	f := newFixture(t, false)
	withOrders(f, 10*time.Minute, errors.New("systemctl failed"))
	_, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err == nil || !strings.Contains(err.Error(), "systemctl failed") || len(f.w.calls) != 0 {
		t.Fatalf("%v, ran %v", err, f.w.calls)
	}
	if list, _ := f.journal.List(); len(list) != 0 {
		t.Errorf("entries %+v", list)
	}
}

func TestDeadlineThatCannotMoveTakesTheChangeBack(t *testing.T) {
	f := newFixture(t, false)
	orders := withOrders(f, 10*time.Minute, nil)
	order := f.runner.OrderRevert
	f.runner.OrderRevert = func(ctx context.Context, id string, at time.Time, stands bool) error {
		_ = order(ctx, id, at, stands)
		if len(*orders) > 1 {
			return errors.New("systemctl failed")
		}
		return nil
	}
	res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Result != ResultRestored || f.w.values["alpha"] != "old" || !strings.Contains(res.Entry.Error, "systemctl failed") {
		t.Fatalf("entry %+v values %v", res.Entry, f.w.values)
	}
}

func TestDeadlineIsRefusedBeforeAnythingRuns(t *testing.T) {
	cases := map[string]struct {
		action string
		after  time.Duration
		noOrd  bool
	}{
		"too short":       {"demo.set", 30 * time.Second, false},
		"too long":        {"demo.set", 25 * time.Hour, false},
		"not reversible":  {"demo.login", 10 * time.Minute, false},
		"no way to order": {"demo.set", 10 * time.Minute, true},
	}
	for name, c := range cases {
		f := newFixture(t, false)
		withOrders(f, c.after, nil)
		if c.noOrd {
			f.runner.OrderRevert = nil
		}
		if _, err := f.runner.Apply(context.Background(), c.action, []string{"alpha", "new"}, []byte("demo-secret")); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if len(f.w.calls) != 0 {
			t.Errorf("%s: ran %v", name, f.w.calls)
		}
	}
}

func TestRevertDueTakesBackOnlyAnOpenDeadlineThatPassed(t *testing.T) {
	f := newFixture(t, false)
	withOrders(f, 10*time.Minute, nil)
	res, _ := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	f.runner.RevertAfter = 0
	plain, _ := f.runner.Apply(context.Background(), "demo.set", []string{"beta", "new"}, nil)

	if _, err := f.runner.RevertDue(context.Background(), res.Entry.ID); !errors.Is(err, ErrRevertNotDue) {
		t.Fatalf("before the deadline: %v", err)
	}
	for _, id := range []string{plain.Entry.ID, "20300102T030405.000000Z-abcdef"} {
		if _, err := f.runner.RevertDue(context.Background(), id); !errors.Is(err, ErrNoOpenRevert) {
			t.Errorf("entry %s without an open deadline: %v", id, err)
		}
	}
	if f.w.values["alpha"] != "new" {
		t.Fatal("a refusal changed the host")
	}

	f.clock = res.Entry.RevertAt
	undo, err := f.runner.RevertDue(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied || undo.Entry.UndoOf != res.Entry.ID || f.w.values["alpha"] != "old" {
		t.Fatalf("undo %+v values %v: %v", undo.Entry, f.w.values, err)
	}
	if !undo.Entry.RevertAt.IsZero() {
		t.Error("the undo got a deadline of its own")
	}
	if orig, _ := f.journal.Get(res.Entry.ID); orig.RevertOpen() || orig.Result != ResultUndone {
		t.Errorf("original %+v", orig)
	}
	if _, err := f.runner.RevertDue(context.Background(), res.Entry.ID); !errors.Is(err, ErrNoOpenRevert) {
		t.Errorf("second revert: %v", err)
	}
}

// An entry as journals hold it today, without a deadline, stays readable, has no open deadline and is written back
// without the new field.
func TestJournalOfTodayStaysValid(t *testing.T) {
	f := newFixture(t, false)
	const id = "20300102T030405.000000Z-a1b2c3"
	today := `{
  "schema": 1, "id": "` + id + `", "time": "2030-01-02T03:04:05Z", "action": "demo.set", "args": ["alpha", "new"],
  "sentence": "Set alpha to new.", "commands": ["demo-set alpha new"], "result": "applied", "sudo_uid": 1000,
  "reversible": true, "previous": {"key": "alpha", "old": "old"}, "check": "passed", "restored": false
}
`
	if err := os.WriteFile(filepath.Join(f.dir, id+".json"), []byte(today), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := f.journal.Get(id)
	if err != nil || e.RevertOpen() || !e.RevertAt.IsZero() || e.Result != ResultApplied {
		t.Fatalf("%+v %v", e, err)
	}
	if err := f.journal.Write(e); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(f.dir, id+".json")); strings.Contains(string(data), "revert_at") {
		t.Errorf("an entry without a deadline names one: %s", data)
	}
	if _, err := f.runner.Undo(context.Background(), id); err != nil || f.w.values["alpha"] != "old" {
		t.Errorf("undo of an entry of today: %v", err)
	}
}

func TestPruneKeepsAnOpenDeadline(t *testing.T) {
	f := newFixture(t, false)
	withOrders(f, 10*time.Minute, nil)
	open, _ := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "v"}, nil)
	f.runner.RevertAfter = 0
	first, _ := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "v"}, nil)
	for i := 0; i < KeepEntries+5; i++ {
		if _, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "v"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.journal.Get(open.Entry.ID); err != nil {
		t.Fatalf("the entry with an open deadline was pruned: %v", err)
	}
	if _, err := f.journal.Get(first.Entry.ID); !errors.Is(err, ErrNoEntry) {
		t.Errorf("an old entry without a deadline survived: %v", err)
	}
	if list, _ := f.journal.List(); len(list) != KeepEntries {
		t.Errorf("%d entries", len(list))
	}
}

func TestTakeBackAfterTheDeadlineIsRecordedAsSuch(t *testing.T) {
	f := newFixture(t, false)
	var audits []AuditEntry
	f.runner.Record = func(a AuditEntry) error { audits = append(audits, a); return nil }
	withOrders(f, 10*time.Minute, nil)
	res, _ := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	f.clock = res.Entry.RevertAt
	if _, err := f.runner.RevertDue(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if len(audits) != 2 || audits[0].Deadline {
		t.Fatalf("audits %+v", audits)
	}
	if got := audits[1]; !got.Deadline || got.UndoOf != res.Entry.ID || got.TakenBack != res.Entry.Sentence || got.Result != ResultApplied {
		t.Errorf("take-back audit %+v", got)
	}
}

func TestFailedTakeBackAfterTheDeadlineIsRecordedToo(t *testing.T) {
	f := newFixture(t, false)
	var audits []AuditEntry
	f.runner.Record = func(a AuditEntry) error { audits = append(audits, a); return nil }
	withOrders(f, 10*time.Minute, nil)
	res, _ := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	// The undo of this entry runs the inverse command; make it fail.
	f.w.failOn = "demo-set alpha old"
	f.clock = res.Entry.RevertAt
	undo, err := f.runner.RevertDue(context.Background(), res.Entry.ID)
	last := audits[len(audits)-1]
	if err == nil && undo.Entry.Result == ResultApplied || !last.Deadline || last.Result == ResultApplied || last.UndoOf != res.Entry.ID {
		t.Fatalf("undo %+v, %v, audit %+v", undo.Entry, err, last)
	}
}

func TestTakeBackThatFailsBeforeAnEntryExistsIsRecorded(t *testing.T) {
	f := newFixture(t, false)
	var audits []AuditEntry
	f.runner.Record = func(a AuditEntry) error { audits = append(audits, a); return nil }
	withOrders(f, 10*time.Minute, nil)
	res, _ := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	f.clock = res.Entry.RevertAt
	// An action this build does not know has no inverse, so the undo cannot even start.
	e, _ := f.journal.Get(res.Entry.ID)
	e.Action = "gone.action"
	if err := f.journal.Write(e); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.RevertDue(context.Background(), res.Entry.ID); err == nil {
		t.Fatal("no error")
	}
	last := audits[len(audits)-1]
	if !last.Deadline || last.Result != ResultFailed || last.UndoOf != res.Entry.ID || last.Action != "gone.action" || !ValidID(last.ID) {
		t.Fatalf("audit %+v", last)
	}
}

// slowExec runs a change that reached its command and waits there; what it gets on goOn decides whether the process then
// ends.
type slowExec struct {
	Executor
	reached chan struct{}
	goOn    chan bool
	once    bool
}

func (s *slowExec) Run(ctx context.Context, c Command) ([]byte, error) {
	if !s.once {
		s.once = true
		close(s.reached)
		if !<-s.goOn {
			panic(stopped{})
		}
	}
	return s.Executor.Run(ctx, c)
}

// slowChange starts a change with a deadline of ten minutes and returns when its first command runs. Its process has a
// clock and an open journal of its own, like the root helper beside it.
func slowChange(t *testing.T, f *fixture) (goOn chan<- bool, done <-chan Result) {
	t.Helper()
	exec := &slowExec{Executor: f.w, reached: make(chan struct{}), goOn: make(chan bool)}
	clock := f.clock
	r := *f.runner
	r.Exec, r.RevertAfter, r.Record = exec, 10*time.Minute, nil
	r.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { clock = clock.Add(time.Hour); return nil }
	results := make(chan Result, 1)
	go func() {
		defer close(results)
		defer func() { _ = recover() }()
		if res, err := r.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil); err == nil {
			results <- res
		}
	}()
	<-exec.reached
	return exec.goOn, results
}

func TestDeadlineThatPassesWhileTheChangeRunsMovesToItsEnd(t *testing.T) {
	f := newFixture(t, false)
	goOn, done := slowChange(t, f)
	e := newest(t, f.runner)
	f.clock = e.RevertAt
	f.runner.LockWait = time.Millisecond
	if _, err := f.runner.RevertDue(context.Background(), e.ID); !errors.Is(err, ErrBusy) || len(f.w.calls) != 0 {
		t.Fatalf("beside the change: %v, ran %v", err, f.w.calls)
	}
	goOn <- true
	res := <-done
	if res.Entry.Result != ResultApplied || !res.Entry.RevertAt.After(e.RevertAt) {
		t.Fatalf("%+v, first deadline %v", res.Entry, e.RevertAt)
	}
	if _, err := f.runner.RevertDue(context.Background(), e.ID); !errors.Is(err, ErrRevertNotDue) || f.w.values["alpha"] != "new" {
		t.Fatalf("at the first deadline: %v %v", err, f.w.values)
	}
	f.clock = res.Entry.RevertAt
	if _, err := f.runner.RevertDue(context.Background(), e.ID); err != nil || f.w.values["alpha"] != "old" {
		t.Fatalf("at the second deadline: %v %v", err, f.w.values)
	}
}

func TestDeadlineThatPassedIsKeptWhenTheChangeThenDies(t *testing.T) {
	f := newFixture(t, false)
	goOn, done := slowChange(t, f)
	f.w.values["alpha"] = "half done"
	e := newest(t, f.runner)
	f.clock = e.RevertAt
	f.runner.LockWait = testwait.Scale(time.Minute)
	taken := make(chan error, 1)
	go func() {
		_, err := f.runner.RevertDue(context.Background(), e.ID)
		taken <- err
	}()
	goOn <- false
	<-done
	if err := <-taken; err != nil || f.w.values["alpha"] != "old" {
		t.Fatalf("%v %v", err, f.w.values)
	}
}

// An unfinished change is undone by hand only once its process is gone, and the same action does not run on top of it.
func TestUnfinishedChangeIsUndoneByHandAndHoldsBackTheNext(t *testing.T) {
	f := newFixture(t, false)
	withOrders(f, 10*time.Minute, nil)
	apply := func() (Result, error) {
		return f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	}
	if !stopAt(f.runner, 1, func() { _, _ = apply() }) || f.w.values["alpha"] != "new" {
		t.Fatalf("not stopped: %v", f.w.values)
	}
	e := newest(t, f.runner)
	if _, err := apply(); !isRefused(err, "qhost host undo "+e.ID) {
		t.Fatalf("second run: %v", err)
	}
	if _, err := f.runner.PreviewUndo(e.ID); err != nil {
		t.Fatal(err)
	}
	if res, err := f.runner.Undo(context.Background(), e.ID); err != nil || res.Entry.UndoOf != e.ID || f.w.values["alpha"] != "old" {
		t.Fatalf("%+v %v %v", res.Entry, err, f.w.values)
	}
	if _, err := apply(); err != nil {
		t.Fatal(err)
	}
}

// A change without a deadline that did not finish, as every one of an earlier release, is neither taken back nor undone.
func TestUnfinishedChangeWithoutADeadlineStaysAsItWas(t *testing.T) {
	f := newFixture(t, false)
	if !stopAt(f.runner, 1, func() {
		_, _ = f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	}) {
		t.Fatal("not stopped")
	}
	e := newest(t, f.runner)
	if _, err := f.runner.RevertDue(context.Background(), e.ID); !errors.Is(err, ErrNoOpenRevert) || e.RevertOpen() {
		t.Errorf("%+v %v", e, err)
	}
	if _, err := f.runner.Undo(context.Background(), e.ID); err == nil {
		t.Error("undone")
	}
}

// A take-back of an unfinished change that fails does not make the change again.
func TestFailedTakeBackOfAnUnfinishedChangeDoesNotRepeatIt(t *testing.T) {
	f := newFixture(t, false)
	withOrders(f, 10*time.Minute, nil)
	stopAt(f.runner, 1, func() { _, _ = f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil) })
	e := newest(t, f.runner)
	f.clock, f.w.calls, f.w.failOn = e.RevertAt, nil, "demo-set alpha old"
	res, err := f.runner.RevertDue(context.Background(), e.ID)
	if err != nil || res.Entry.Result != ResultFailed || !slices.Equal(f.w.calls, []string{"demo-set alpha old"}) {
		t.Fatalf("%+v %v, ran %v", res.Entry, err, f.w.calls)
	}
	if e, err := f.journal.Get(e.ID); err != nil || e.RevertOpen() {
		t.Errorf("the deadline is still open: %+v %v", e, err)
	}
	f.w.failOn = ""
	if _, err := f.runner.Undo(context.Background(), e.ID); err != nil || f.w.values["alpha"] != "old" {
		t.Errorf("the undo by hand: %v %v", err, f.w.values)
	}
}

// A take-back that finds nothing to undo ends the deadline, so that the same change can run again.
func TestRefusedTakeBackOfAnUnfinishedChangeDoesNotHoldBackTheNext(t *testing.T) {
	f := newFileFixture(t)
	p := filepath.Join(f.root, "app.conf")
	now := f.runner.Now
	e := writeStopped(t, f, p, "planned\n")
	if err := os.Remove(f.keyPath()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.RevertDue(t.Context(), e.ID); !isRefused(err, "is missing") || content(t, p) != "planned\n" {
		t.Fatalf("take-back: %v", err)
	}
	f.runner.Now = now
	if res := f.apply(t, ActionFileWrite, p, "again\n"); res.Entry.Result != ResultApplied {
		t.Errorf("the next run: %+v", res.Entry)
	}
}

// A take-back at the deadline of a change that never began is no failure and says that nothing was to be done.
func TestTakeBackWithoutWorkIsNoFailure(t *testing.T) {
	for action, want := range map[string]string{"firewall.close, ufw": "is as it was before", "file.rename": "nothing to take back"} {
		h := cutHosts()[action](t)
		before := h.state(t)
		if !stopAt(h.r, 0, func() { h.apply(t) }) {
			t.Fatal("not stopped")
		}
		e := newest(t, h.r)
		h.r.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
		if res := takeBackNow(t, h.r, e.ID); !strings.Contains(res.Entry.Sentence, want) || res.Entry.Error != "" || h.state(t) != before {
			t.Errorf("%s: %+v", action, res.Entry)
		}
	}
}

func TestOnlyAChangeThatStandsIsConfirmable(t *testing.T) {
	stands := Entry{Result: ResultApplied, RevertAt: time.Now()}
	cut, notRestored := stands, stands
	cut.Result = ResultPending
	notRestored.Result, notRestored.NotRestored = ResultFailed, true
	for name, c := range map[string]struct {
		e                  Entry
		confirmable, stuck bool
	}{"stands": {stands, true, false}, "cut off": {cut, false, true}, "not restored": {notRestored, false, true}, "none": {Entry{}, false, false}} {
		if c.e.Confirmable() != c.confirmable || c.e.OpenHalfMade() != c.stuck {
			t.Errorf("%s: %v %v", name, c.e.Confirmable(), c.e.OpenHalfMade())
		}
	}
}
