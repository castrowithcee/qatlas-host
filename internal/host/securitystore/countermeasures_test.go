package securitystore

import (
	"cmp"
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/sqlite"
)

// openStore is a store with one open suspicion of demo.
func openStore(t *testing.T) (*Store, Suspicion) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	x := Suspicion{Time: base, User: "demo", Address: "192.0.2.1"}
	if added, err := s.AddSuspicion(context.Background(), x); err != nil || !added {
		t.Fatal(added, err)
	}
	return s, x
}

func TestAnOpenSuspicionFollowsTheSessionOfAFurtherLogin(t *testing.T) {
	s, x := openStore(t)
	ctx := context.Background()
	x.Session, x.SessionStart = "42", base.Add(time.Minute)
	id, err := s.FollowSuspicion(ctx, x)
	list, _ := s.OpenSuspicions(ctx)
	if err != nil || id != 1 || list[0].Session != "42" || !list[0].SessionStart.Equal(x.SessionStart) {
		t.Fatalf("follow = %d, %v, %+v", id, err, list)
	}
	x.User = "other"
	if id, err := s.FollowSuspicion(ctx, x); id != 0 || err != nil {
		t.Fatal(id, err)
	}
}

func TestCountermeasuresAreKeptOnceForAnOpenSuspicion(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	for _, proposal := range []string{"", "h-1", ""} {
		if err := s.KeepCountermeasure(ctx, Countermeasure{Suspicion: 1, Action: "user.lock", Args: []string{"demo"}, Proposal: proposal}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.Countermeasures(ctx); err != nil || len(got) != 1 || got[0].Proposal != "h-1" || got[0].Args[0] != "demo" {
		t.Fatalf("kept = %+v, %v", got, err)
	}
	if err := cmp.Or(s.ClearSuspicion(ctx, 1, "was me", base), s.Prune(ctx, base)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Countermeasures(ctx); err != nil || len(got) != 0 {
		t.Fatalf("of a cleared one = %+v, %v", got, err)
	}
	if err := s.Prune(ctx, base.Add(2*Retention)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM countermeasure").Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d left, %v", n, err)
	}
}

// A suspicion from before the countermeasures stays open and has none yet.
func TestDatabaseOfTheSixthFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_security.sql", "0002_assessment.sql", "0003_bans.sql", "0004_breakin.sql", "0005_persistence.sql", "0006_suspicion_session.sql"} {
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
	if _, err := db.SQL().Exec("INSERT INTO suspicion (ts, user, address, failures, banned_by, session, session_start) VALUES (?, 'demo', '192.0.2.1', 12, '', '42', 7)", base.Unix()); err != nil {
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
	if list, err := s.OpenSuspicions(context.Background()); err != nil || len(list) != 1 || list[0].Session != "42" {
		t.Fatalf("suspicions = %+v, %v", list, err)
	}
	if got, err := s.Countermeasures(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("countermeasures = %+v, %v", got, err)
	}
}
