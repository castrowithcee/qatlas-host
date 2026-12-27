package securitystore

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/sqlite"
)

func TestDatabaseOfTheThirdFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_security.sql", "0002_assessment.sql", "0003_bans.sql"} {
		data, err := fs.ReadFile(migrationFiles, "migrations/"+n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: data}
	}
	db, err := sqlite.Open(path, sqlite.Options{Migrations: old})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if list, err := s.OpenSuspicions(context.Background()); err != nil || len(list) != 0 {
		t.Fatalf("suspicions = %v, %v", list, err)
	}
}

func TestFailuresAreBounded(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	for i := range MaxFailuresPerAddress + 5 {
		for range 2 { // the same event read again adds nothing
			if err := s.AddFailure(ctx, "192.0.2.1", base.Add(time.Duration(i)*time.Second), 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.TrimFailures(ctx); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		n, err := s.Failures(ctx, "192.0.2.1", base, base.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(); n != MaxFailuresPerAddress {
		t.Fatalf("kept %d", n)
	}
	if err := s.Prune(ctx, base.Add(2*Retention)); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Fatalf("kept %d after the retention", n)
	}
}

func TestASuspicionStaysUntilClearedWithAReason(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if added, err := s.AddSuspicion(ctx, Suspicion{Time: base, User: "demo", Address: "192.0.2.1", Failures: 10}); !added || err != nil {
		t.Fatal(added, err)
	}
	if err := s.Prune(ctx, base.Add(2*Retention)); err != nil {
		t.Fatal(err)
	}
	list, err := s.OpenSuspicions(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("open = %v, %v", list, err)
	}
	if err := s.ClearSuspicion(ctx, list[0].ID, " ", base); err == nil {
		t.Fatal("cleared without a reason")
	}
	if err := s.ClearSuspicion(ctx, list[0].ID, "was me", base); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearSuspicion(ctx, list[0].ID, "again", base); !errors.Is(err, ErrNoSuspicion) {
		t.Fatal(err)
	}
}

func TestASuspicionKeepsItsSession(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, start := context.Background(), base.Add(123456*time.Microsecond)
	for _, x := range []Suspicion{{Time: base, User: "demo", Address: "192.0.2.1", Session: "42", SessionStart: start}, {Time: base, User: "demo", Address: "192.0.2.2"}} {
		if added, err := s.AddSuspicion(ctx, x); !added || err != nil {
			t.Fatal(added, err)
		}
	}
	list, err := s.OpenSuspicions(ctx)
	if err != nil || len(list) != 2 || list[1].Session != "42" || !list[1].SessionStart.Equal(start) || list[0].Session != "" || !list[0].SessionStart.IsZero() {
		t.Fatalf("open = %+v, %v", list, err)
	}
}

// A suspicion of a host before the sessions were stored stays open and has none.
func TestDatabaseOfTheFifthFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_security.sql", "0002_assessment.sql", "0003_bans.sql", "0004_breakin.sql", "0005_persistence.sql"} {
		data, err := fs.ReadFile(migrationFiles, "migrations/"+n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: data}
	}
	db, err := sqlite.Open(path, sqlite.Options{Migrations: old})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SQL().Exec("INSERT INTO suspicion (ts, user, address, failures, banned_by) VALUES (?, 'demo', '192.0.2.1', 12, 'fail2ban')", base.Unix()); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := Suspicion{ID: 1, Time: base, User: "demo", Address: "192.0.2.1", Failures: 12, BannedBy: "fail2ban"}
	if list, err := s.OpenSuspicions(context.Background()); err != nil || len(list) != 1 || list[0] != want {
		t.Fatalf("suspicions = %+v, %v", list, err)
	}
}
