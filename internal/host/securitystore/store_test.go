package securitystore

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

var base = time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), File)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func TestMigrationCountIsSchemaVersion(t *testing.T) {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil || len(entries) != schemaVersion {
		t.Fatalf("%d migrations, err %v, want %d", len(entries), err, schemaVersion)
	}
}

func TestNewerDatabaseIsRefusedAndKept(t *testing.T) {
	s, path := openTemp(t)
	if _, err := s.db.Exec("INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, 'later', '2099-01-01T00:00:00Z')", schemaVersion+1); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Open(path)
	formatnumtest.Refused(t, err, path)
	formatnumtest.Unchanged(t, path, string(before))
}

func TestOriginsKeepTheirStateAndMarkingChangesOnlyUnknownOnes(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	if seen, known, err := s.Origin(ctx, "192.0.2.1"); err != nil || seen || known {
		t.Fatalf("unseen: %v %v %v", seen, known, err)
	}
	if err := s.SeeOrigin(ctx, "192.0.2.1", base, false); err != nil {
		t.Fatal(err)
	}
	// A later login does not make an origin known.
	if err := s.SeeOrigin(ctx, "192.0.2.1", base.Add(time.Hour), true); err != nil {
		t.Fatal(err)
	}
	if seen, known, _ := s.Origin(ctx, "192.0.2.1"); !seen || known {
		t.Fatalf("seen %v known %v", seen, known)
	}
	if changed, err := s.MarkKnown(ctx, "192.0.2.1", base); err != nil || !changed {
		t.Fatalf("mark: %v %v", changed, err)
	}
	if changed, err := s.MarkKnown(ctx, "192.0.2.1", base); err != nil || changed {
		t.Fatalf("mark again: %v %v", changed, err)
	}
	if changed, err := s.MarkKnown(ctx, "192.0.2.2", base); err != nil || !changed {
		t.Fatalf("mark an unseen origin: %v %v", changed, err)
	}
}

func TestItemsAddAndDrop(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	if err := s.SetItems(ctx, "k", []string{"a", "b"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetItems(ctx, "k", []string{"b", "c"}, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Items(ctx, "k")
	if err != nil || len(got) != 2 || !got["b"] || !got["c"] {
		t.Fatalf("items %v, %v", got, err)
	}
	if other, _ := s.Items(ctx, "other"); len(other) != 0 {
		t.Fatalf("other kind: %v", other)
	}
}

func TestPruneKeepsRecentAnomaliesAndTheState(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	now := base.Add(2 * Retention)
	for _, at := range []time.Time{now.Add(-Retention - time.Hour), now.Add(-time.Hour)} {
		if _, err := s.Add(ctx, Anomaly{Time: at, Kind: KindPortOpened, Detail: "tcp/1"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SeeOrigin(ctx, "192.0.2.1", base, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(ctx, now); err != nil {
		t.Fatal(err)
	}
	list, err := s.Recent(ctx, 10)
	if err != nil || len(list) != 1 || !list[0].Time.Equal(now.Add(-time.Hour)) {
		t.Fatalf("history %+v, %v", list, err)
	}
	if seen, _, _ := s.Origin(ctx, "192.0.2.1"); !seen {
		t.Fatal("an origin aged out")
	}
	if oldest, ok, err := s.Oldest(ctx); err != nil || !ok || !oldest.Equal(now.Add(-time.Hour)) {
		t.Fatalf("oldest %v %v %v", oldest, ok, err)
	}
	if _, err := s.Compact(ctx, now); err != nil {
		t.Fatal(err)
	}
}

func TestRecentIsNewestFirstAndLimited(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	var kinds []string
	for i, k := range []string{KindAdminAdded, KindPortOpened, KindSSHKeyAdded} {
		if _, err := s.Add(ctx, Anomaly{Time: base.Add(time.Duration(i) * time.Minute), Kind: k}); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := s.Recent(ctx, 2)
	for _, a := range list {
		kinds = append(kinds, a.Kind)
	}
	if !slices.Equal(kinds, []string{KindSSHKeyAdded, KindPortOpened}) {
		t.Fatalf("kinds %v", kinds)
	}
}
