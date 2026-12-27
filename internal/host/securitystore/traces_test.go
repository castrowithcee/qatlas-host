package securitystore

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/sqlite"
)

func TestDatabaseOfTheFourthFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_security.sql", "0002_assessment.sql", "0003_bans.sql", "0004_breakin.sql"} {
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
	if list, err := s.OpenTraceFindings(context.Background()); err != nil || len(list) != 0 {
		t.Fatalf("findings = %v, %v", list, err)
	}
}

func TestGoneTracesArePrunedButNotOpenFindings(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, never := context.Background(), func(string) bool { return false }
	if _, err := s.SyncTraces(ctx, base, []Trace{{Key: "old"}}, never, true); err != nil {
		t.Fatal(err)
	}
	found, err := s.SyncTraces(ctx, base, []Trace{{Key: "old"}, {Key: "new", Unexplained: true}, {Key: "accepted", Unexplained: true}}, never, false)
	if err != nil || len(found) != 2 {
		t.Fatalf("found %+v, %v", found, err)
	}
	if err := s.AcceptTrace(ctx, found[1].ID, base); err != nil {
		t.Fatal(err)
	}
	if err := s.AcceptTrace(ctx, found[1].ID, base); err != ErrNoTraceFinding {
		t.Fatalf("second accept: %v", err)
	}
	if _, err := s.SyncTraces(ctx, base, nil, never, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(ctx, base.Add(Retention+time.Hour)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM trace").Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d traces left, %v", n, err)
	}
	if list, err := s.OpenTraceFindings(ctx); err != nil || len(list) != 1 || !list[0].Gone {
		t.Fatalf("open = %+v, %v", list, err)
	}
}

func TestAnAcceptedFindingThatWasGoneIsOneAgainWhenItReturns(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, never := context.Background(), func(string) bool { return false }
	trace := []Trace{{Key: "account", Unexplained: true}}
	for _, round := range []string{"new", "back after it was removed and accepted"} {
		found, err := s.SyncTraces(ctx, base, trace, never, false)
		if err != nil || len(found) != 1 {
			t.Fatalf("%s: found %+v, %v", round, found, err)
		}
		if _, err := s.SyncTraces(ctx, base, nil, never, false); err != nil {
			t.Fatal(err)
		}
		if err := s.AcceptTrace(ctx, found[0].ID, base); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := s.OpenTraceFindings(ctx); err != nil || len(list) != 0 {
		t.Fatalf("findings = %+v, %v", list, err)
	}
}
