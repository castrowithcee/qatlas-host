package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// finishedChange is the journal entry of a finished change.
func finishedChange(t *testing.T, f *fixture) Entry {
	t.Helper()
	res, err := f.runner.Apply(context.Background(), "demo.set", []string{"alpha", "new"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e, err := f.journal.Get(res.Entry.ID)
	if err != nil || !e.EndedAt.After(e.Time) {
		t.Fatalf("entry %+v, %v", e, err)
	}
	return e
}

// changeTimes are those of a journal in which nothing runs.
func changeTimes(t *testing.T, f *fixture) func(time.Time, bool) string {
	t.Helper()
	running, at, err := ChangeTimes(f.dir, os.Getuid())
	if running || err != nil {
		t.Fatalf("running %v, %v", running, err)
	}
	return at
}

func TestChangeTimesNameTheChangeThatRan(t *testing.T) {
	f := newFixture(t, false)
	e := finishedChange(t, f)
	cut := e
	cut.Time, cut.EndedAt, cut.Result = e.Time.Add(time.Hour), time.Time{}, ResultPending
	cut.ID = "20300102T040405.000000Z-abcdef"
	if err := f.journal.Write(cut); err != nil {
		t.Fatal(err)
	}
	at := changeTimes(t, f)
	for _, c := range []struct {
		when time.Time
		want string
	}{{e.Time, e.ID}, {e.EndedAt, e.ID}, {e.Time.Add(-time.Nanosecond), ""}, {e.EndedAt.Add(time.Nanosecond), ""}, {cut.Time, ""}} {
		if got := at(c.when, false); got != c.want {
			t.Errorf("at %v: %q, want %q", c.when, got, c.want)
		}
	}
}

func TestOnlyAChangeOfUserFilesExplainsAFileOfAUser(t *testing.T) {
	f := newFixture(t, false)
	e := finishedChange(t, f)
	if got := changeTimes(t, f)(e.Time, true); got != "" {
		t.Errorf("another change explains a file of a user: %q", got)
	}
	e.Action = ActionBackupRestoreServices
	if err := f.journal.Write(e); err != nil {
		t.Fatal(err)
	}
	if got := changeTimes(t, f)(e.Time, true); got != e.ID {
		t.Errorf("a restore does not explain a crontab: %q", got)
	}
}

func TestARunningChangeIsSeen(t *testing.T) {
	f := newFixture(t, false)
	unlock, err := f.journal.Lock()
	if err != nil {
		t.Fatal(err)
	}
	running, _, err := ChangeTimes(f.dir, os.Getuid())
	if !running || err != nil {
		t.Errorf("running %v, %v while a change holds the lock", running, err)
	}
	unlock()
	changeTimes(t, f)
}

func TestChangeTimesWithoutAJournalMakesNone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	if running, at, err := ChangeTimes(dir, os.Getuid()); running || err != nil || at(time.Now(), false) != "" {
		t.Errorf("running %v, %v", running, err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("the journal was made: %v", err)
	}
}
