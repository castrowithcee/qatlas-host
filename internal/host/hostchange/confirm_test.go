package hostchange

import (
	"context"
	"errors"
	"testing"
	"time"
)

func loginAt(at time.Time) func() (time.Time, error) {
	return func() (time.Time, error) { return at, nil }
}

// applyWithDeadline makes a change with a deadline of ten minutes and returns its journal entry.
func applyWithDeadline(t *testing.T, f *fixture) Entry {
	t.Helper()
	withOrders(f, 10*time.Minute, nil)
	res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err != nil || !res.Entry.RevertOpen() || res.Entry.RevertOrderedAt.Before(res.Entry.Time) {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	return res.Entry
}

func TestConfirmRefusesALoginThatBeganBeforeTheChangeStood(t *testing.T) {
	f := newFixture(t, false)
	e := applyWithDeadline(t, f)
	for name, began := range map[string]time.Time{
		"open before the change": e.Time.Add(-time.Hour),
		"during the change":      e.RevertOrderedAt.Add(-time.Nanosecond),
		"as the change stood":    e.RevertOrderedAt,
	} {
		if _, err := f.runner.Confirm(e.ID, loginAt(began)); !errors.Is(err, ErrNoNewLogin) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if stored, _ := f.journal.Get(e.ID); !stored.RevertOpen() || !stored.ConfirmedAt.IsZero() {
		t.Fatalf("a refused confirmation changed the entry: %+v", stored)
	}
}

func TestConfirmRefusesWhenNoLoginIsFound(t *testing.T) {
	f := newFixture(t, false)
	e := applyWithDeadline(t, f)
	noLogin := func() (time.Time, error) { return time.Time{}, ErrNoSSHLogin }
	for name, login := range map[string]func() (time.Time, error){"not found": noLogin, "no way to look": nil} {
		if _, err := f.runner.Confirm(e.ID, login); !errors.Is(err, ErrNoNewLogin) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if stored, _ := f.journal.Get(e.ID); !stored.RevertOpen() {
		t.Fatalf("entry %+v", stored)
	}
}

func TestConfirmFromANewLoginKeepsTheChange(t *testing.T) {
	f := newFixture(t, false)
	e := applyWithDeadline(t, f)
	got, err := f.runner.Confirm(e.ID, loginAt(e.RevertOrderedAt.Add(time.Minute)))
	if err != nil || got.ConfirmedAt.IsZero() || got.RevertOpen() || !got.RevertAt.Equal(e.RevertAt) {
		t.Fatalf("%+v %v", got, err)
	}
	if stored, _ := f.journal.Get(e.ID); !stored.ConfirmedAt.Equal(got.ConfirmedAt) || stored.RevertOpen() {
		t.Fatalf("journal %+v", stored)
	}

	f.clock = e.RevertAt.Add(time.Hour)
	if _, err := f.runner.RevertDue(context.Background(), e.ID); !errors.Is(err, ErrNoOpenRevert) {
		t.Fatalf("a confirmed change was due: %v", err)
	}
	if f.w.values["alpha"] != "new" {
		t.Fatalf("a confirmed change was taken back: %v", f.w.values)
	}
	if _, err := f.runner.Confirm(e.ID, loginAt(f.clock)); !errors.Is(err, ErrNoOpenRevert) {
		t.Errorf("second confirmation: %v", err)
	}
}

func TestConfirmRefusesAChangeWithoutOpenDeadline(t *testing.T) {
	f := newFixture(t, false)
	plain, _ := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	for _, id := range []string{plain.Entry.ID, "20300102T030405.000000Z-abcdef"} {
		if _, err := f.runner.Confirm(id, loginAt(f.clock.Add(time.Hour))); !errors.Is(err, ErrNoOpenRevert) {
			t.Errorf("%s: %v", id, err)
		}
	}
}
