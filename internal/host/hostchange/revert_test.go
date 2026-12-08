package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type order struct {
	id string
	at time.Time
}

// withOrders lets the runner of the fixture order a revert and records each order; fail makes ordering fail.
func withOrders(f *fixture, after time.Duration, fail error) *[]order {
	var orders []order
	f.runner.RevertAfter = after
	f.runner.OrderRevert = func(_ context.Context, id string, at time.Time) error {
		orders = append(orders, order{id, at})
		return fail
	}
	return &orders
}

func TestRevertIsOrderedOnlyAfterTheChangeStands(t *testing.T) {
	f := newFixture(t, false)
	orders := withOrders(f, 10*time.Minute, nil)
	res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	if len(*orders) != 1 || (*orders)[0].id != res.Entry.ID {
		t.Fatalf("orders %+v for entry %s", *orders, res.Entry.ID)
	}
	at := (*orders)[0].at
	if at.Before(res.Entry.Time.Add(10*time.Minute)) || at.Nanosecond() != 0 || at.Location() != time.UTC {
		t.Errorf("deadline %v for a change at %v", at, res.Entry.Time)
	}
	stored, err := f.journal.Get(res.Entry.ID)
	if err != nil || !stored.RevertAt.Equal(at) || !stored.RevertOpen() {
		t.Fatalf("journal entry %+v, %v", stored, err)
	}
}

func TestNoRevertIsOrderedForAFailedChange(t *testing.T) {
	failing := newFixture(t, false)
	failing.w.failOn = "demo-set alpha-copy 'it'\\''s new'"
	for name, f := range map[string]*fixture{"failed check": newFixture(t, true), "failed command": failing} {
		orders := withOrders(f, 10*time.Minute, nil)
		res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
		if err != nil || res.Entry.Result == ResultApplied || len(*orders) != 0 || !res.Entry.RevertAt.IsZero() {
			t.Errorf("%s: result %q, orders %+v, %v", name, res.Entry.Result, *orders, err)
		}
	}
}

func TestFailedOrderTakesTheChangeBack(t *testing.T) {
	f := newFixture(t, false)
	withOrders(f, 10*time.Minute, errors.New("systemctl failed"))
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
