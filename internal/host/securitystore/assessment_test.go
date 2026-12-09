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

func ids(list []Finding) (out []string) {
	for _, f := range list {
		out = append(out, f.ID)
	}
	return out
}

func assessed(t *testing.T, s *Store, at time.Time, score int, checked []string, open ...Finding) (opened, gone []string) {
	t.Helper()
	return assessedAccepting(t, s, at, score, checked, nil, open...)
}

func assessedAccepting(t *testing.T, s *Store, at time.Time, score int, checked, accepted []string, open ...Finding) (opened, gone []string) {
	t.Helper()
	o, g, err := s.Assessed(context.Background(), at, score, open, accepted, checked)
	if err != nil {
		t.Fatal(err)
	}
	return ids(o), ids(g)
}

func TestAssessedOpensAndClosesFindingsAndReopensOneThatCameBack(t *testing.T) {
	s, _ := openTemp(t)
	checked := []string{"ssh", "firewall"}
	a := Finding{ID: "ssh.password", Check: "ssh", Urgency: "critical", Subject: "password login"}
	b := Finding{ID: "firewall.off", Check: "firewall", Urgency: "important", Subject: "firewall off"}
	if o, g := assessed(t, s, base, 67, checked, a, b); !slices.Equal(o, []string{"ssh.password", "firewall.off"}) || g != nil {
		t.Fatalf("first: opened %v gone %v", o, g)
	}
	// The same findings open nothing; a new text is taken.
	b.Subject = "firewall still off"
	if o, g := assessed(t, s, base.Add(time.Hour), 67, checked, a, b); o != nil || g != nil {
		t.Fatalf("again: opened %v gone %v", o, g)
	}
	if o, g := assessed(t, s, base.Add(2*time.Hour), 92, checked, b); o != nil || !slices.Equal(g, []string{"ssh.password"}) {
		t.Fatalf("fixed: opened %v gone %v", o, g)
	}
	if o, g := assessed(t, s, base.Add(3*time.Hour), 67, checked, a, b); !slices.Equal(o, []string{"ssh.password"}) || g != nil {
		t.Fatalf("back: opened %v gone %v", o, g)
	}
	opened, gone, err := s.FindingChanges(context.Background(), base.Add(-time.Second), base.Add(3*time.Hour))
	if err != nil || !slices.Equal(ids(opened), []string{"ssh.password", "firewall.off", "ssh.password"}) || !slices.Equal(ids(gone), []string{"ssh.password"}) {
		t.Fatalf("changes: opened %v gone %v, %v", ids(opened), ids(gone), err)
	}
	if opened[1].Subject != "firewall still off" || !gone[0].GoneAt.Equal(base.Add(2*time.Hour)) {
		t.Fatalf("opened %+v gone %+v", opened[1], gone[0])
	}
	// The period starts after the first look.
	if opened, _, _ := s.FindingChanges(context.Background(), base, base.Add(3*time.Hour)); !slices.Equal(ids(opened), []string{"ssh.password"}) {
		t.Fatalf("later period: %v", ids(opened))
	}
}

func TestAssessedKeepsTheFindingsOfACheckThatCouldNotSay(t *testing.T) {
	s, _ := openTemp(t)
	f := Finding{ID: "updates.security", Check: "security-updates", Urgency: "important", Subject: "updates"}
	assessed(t, s, base, 92, []string{"security-updates"}, f)
	if o, g := assessed(t, s, base.Add(time.Hour), 100, []string{"ssh"}); o != nil || g != nil {
		t.Fatalf("unreadable check: opened %v gone %v", o, g)
	}
	if o, g := assessed(t, s, base.Add(2*time.Hour), 92, []string{"security-updates"}, f); o != nil || g != nil {
		t.Fatalf("readable again: opened %v gone %v", o, g)
	}
}

func TestAnAcceptedFindingIsNotGoneUntilItIsNoLongerFound(t *testing.T) {
	s, _ := openTemp(t)
	checked := []string{"ssh"}
	f := Finding{ID: "ssh.password", Check: "ssh", Urgency: "critical", Subject: "password login"}
	assessed(t, s, base, 75, checked, f)
	if o, g := assessedAccepting(t, s, base.Add(time.Hour), 100, checked, []string{f.ID}); o != nil || g != nil {
		t.Fatalf("accepted: opened %v gone %v", o, g)
	}
	// An accepted finding without an open row gets none.
	if o, g := assessedAccepting(t, s, base.Add(time.Hour), 100, checked, []string{f.ID, "ssh.root"}); o != nil || g != nil {
		t.Fatalf("accepted unknown: opened %v gone %v", o, g)
	}
	if o, g := assessed(t, s, base.Add(2*time.Hour), 100, checked); o != nil || !slices.Equal(g, []string{f.ID}) {
		t.Fatalf("no longer found: opened %v gone %v", o, g)
	}
	opened, gone, err := s.FindingChanges(context.Background(), base, base.Add(2*time.Hour))
	if err != nil || opened != nil || len(gone) != 1 || !gone[0].GoneAt.Equal(base.Add(2*time.Hour)) {
		t.Fatalf("changes: opened %v gone %+v, %v", ids(opened), gone, err)
	}
}

func TestScoresKeepTheLastValueOfADay(t *testing.T) {
	s, _ := openTemp(t)
	day := time.Date(2001, 2, 3, 0, 0, 0, 0, time.UTC)
	for _, x := range []struct {
		at    time.Duration
		score int
	}{{2 * time.Hour, 50}, {20 * time.Hour, 60}, {26 * time.Hour, 70}, {30 * time.Hour, 80}} {
		assessed(t, s, day.Add(x.at), x.score, nil)
	}
	// Before the first score nothing, then the last of each day.
	ends := []time.Time{day.Add(time.Hour), day.Add(23 * time.Hour), day.Add(48 * time.Hour)}
	got, err := s.Scores(context.Background(), ends)
	if err != nil || !slices.Equal(got, []int{60, 80}) {
		t.Fatalf("scores %v, %v", got, err)
	}
}

func TestBetweenCountsByKindAndListsTheLastInTimeOrder(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	add := func(at time.Duration, kind, addr string) {
		if _, err := s.Add(ctx, Anomaly{Time: base.Add(at), Kind: kind, Address: addr}); err != nil {
			t.Fatal(err)
		}
	}
	add(-time.Hour, KindLoginRoot, "192.0.2.1") // before the period
	add(time.Minute, KindLoginFailures, "192.0.2.2")
	add(2*time.Minute, KindPortOpened, "")
	add(3*time.Minute, KindLoginFailures, "192.0.2.3")
	counts, recent, err := s.Between(ctx, base, base.Add(time.Hour), 2)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(counts, []KindCount{{KindLoginFailures, 2}, {KindPortOpened, 1}}) {
		t.Fatalf("counts %v", counts)
	}
	if len(recent) != 2 || recent[0].Kind != KindPortOpened || recent[1].Address != "192.0.2.3" {
		t.Fatalf("recent %+v", recent)
	}
}

func TestPruneDropsOldGoneFindingsAndScoresButKeepsOpenOnes(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	checked := []string{"c"}
	open := Finding{ID: "open", Check: "c", Urgency: "note"}
	assessed(t, s, base, 98, checked, open, Finding{ID: "old", Check: "c", Urgency: "note"})
	assessed(t, s, base.Add(time.Hour), 98, checked, open)
	now := base.Add(Retention + 2*time.Hour)
	if err := s.Prune(ctx, now); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM finding").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("%d findings left, %v", rows, err)
	}
	if got, _ := s.Scores(ctx, []time.Time{now}); len(got) != 0 {
		t.Fatalf("scores left: %v", got)
	}
	if o, _ := assessed(t, s, now, 98, checked, open); o != nil {
		t.Fatalf("the open finding was opened again: %v", o)
	}
}

// A database of the first format, as hosts have it before the assessment was stored, keeps its data and gets the new tables.
func TestDatabaseOfTheFirstFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	first, err := fs.ReadFile(migrationFiles, "migrations/0001_security.sql")
	if err != nil {
		t.Fatal(err)
	}
	old, err := sqlite.Open(path, sqlite.Options{Migrations: fstest.MapFS{"0001_security.sql": {Data: first}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.SQL().Exec("INSERT INTO meta (key, value) VALUES ('baseline.auth', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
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
	if o, _ := assessed(t, s, base, 100, nil, Finding{ID: "x", Check: "c", Urgency: "note"}); !slices.Equal(o, []string{"x"}) {
		t.Fatalf("opened %v", o)
	}
}
