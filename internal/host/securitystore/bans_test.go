package securitystore

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/sqlite"
)

func ban(jail, address string) Ban { return Ban{Tool: "fail2ban", Jail: jail, Address: address} }

func began(t *testing.T, s *Store, from, to time.Time) []string {
	t.Helper()
	list, err := s.BansBetween(context.Background(), from, to)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range list {
		out = append(out, b.Jail+" "+b.Address)
	}
	return out
}

func TestBanCountsOnceWhileActiveAndAgainAfterABreak(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	one := []Ban{ban("sshd", "192.0.2.1")}
	for i, active := range [][]Ban{one, one, nil, one} {
		if err := s.SeeBans(ctx, base.Add(time.Duration(i)*time.Minute), active, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := began(t, s, base.Add(-time.Second), base.Add(time.Hour)); !slices.Equal(got, []string{"sshd 192.0.2.1", "sshd 192.0.2.1"}) {
		t.Fatalf("began %v", got)
	}
	// Only the ban of the fourth look is in a period that starts after the first.
	if got := began(t, s, base.Add(time.Minute), base.Add(time.Hour)); len(got) != 1 {
		t.Fatalf("began later %v", got)
	}
}

func TestBanOfAToolThatWasNotReadStaysOpen(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	one := []Ban{ban("sshd", "192.0.2.1")}
	keep := func(Ban) bool { return true }
	for i, c := range []struct {
		active []Ban
		keep   func(Ban) bool
	}{{one, nil}, {nil, keep}, {one, nil}} {
		if err := s.SeeBans(ctx, base.Add(time.Duration(i)*time.Minute), c.active, c.keep); err != nil {
			t.Fatal(err)
		}
	}
	if got := began(t, s, base.Add(-time.Second), base.Add(time.Hour)); len(got) != 1 {
		t.Fatalf("began %v", got)
	}
}

func TestPruneRemovesEndedBansAfterTheRetentionAndKeepsOpenOnes(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	if err := s.SeeBans(ctx, base, []Ban{ban("sshd", "192.0.2.1"), ban("sshd", "192.0.2.2")}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SeeBans(ctx, base.Add(time.Minute), []Ban{ban("sshd", "192.0.2.2")}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(ctx, base.Add(Retention).Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := began(t, s, base.Add(-time.Second), base.Add(time.Hour)); len(got) != 2 {
		t.Fatalf("before the retention %v", got)
	}
	if err := s.Prune(ctx, base.Add(Retention).Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := began(t, s, base.Add(-time.Second), base.Add(time.Hour)); !slices.Equal(got, []string{"sshd 192.0.2.2"}) {
		t.Fatalf("after the retention %v", got)
	}
}

// A database of the second format, as hosts have it before the bans were stored, keeps its data and gets the table.
func TestDatabaseOfTheSecondFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_security.sql", "0002_assessment.sql"} {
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
	if _, err := db.SQL().Exec("INSERT INTO meta (key, value) VALUES ('baseline.auth', 1)"); err != nil {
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
	ctx := context.Background()
	if _, ok, err := s.Meta(ctx, "baseline.auth"); !ok || err != nil {
		t.Fatalf("the old data is gone: %v %v", ok, err)
	}
	if err := s.SeeBans(ctx, base, []Ban{ban("sshd", "192.0.2.1")}, nil); err != nil {
		t.Fatal(err)
	}
}
