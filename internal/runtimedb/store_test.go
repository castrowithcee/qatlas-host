package runtimedb

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castrowithcee/qatlas-kit/sqlite"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

// probe is a table of the test that registers a retention like a later table would.
var probe = []Table{{Name: "probe", TimeColumn: "ts", Keep: time.Hour}}

func openProbe(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), File)
	s, err := open(path, probe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.db.Exec("CREATE TABLE probe (ts INTEGER NOT NULL, note TEXT)"); err != nil {
		t.Fatal(err)
	}
	return s, path
}

func insert(t *testing.T, s *Store, ts time.Time) {
	t.Helper()
	if _, err := s.db.Exec("INSERT INTO probe (ts, note) VALUES (?, 'x')", ts.Unix()); err != nil {
		t.Fatal(err)
	}
}

func TestOpenCreatesPrivateFileWithFormatNumber(t *testing.T) {
	s, path := openProbe(t)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("stat = %v, %v", info, err)
	}
	var version int
	if err := s.db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version = %d, %v", version, err)
	}
	var id int
	if err := s.db.QueryRow("PRAGMA application_id").Scan(&id); err != nil || id != applicationID {
		t.Fatalf("application_id = %d, %v", id, err)
	}
	if err := CheckFormat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}

func TestPruneDeletesOnlyExpiredRowsOfRegisteredTables(t *testing.T) {
	s, _ := openProbe(t)
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	insert(t, s, now.Add(-2*time.Hour))
	insert(t, s, now.Add(-30*time.Minute))
	if oldest, ok, err := s.Oldest(context.Background()); err != nil || !ok || !oldest.Equal(now.Add(-2*time.Hour)) {
		t.Fatalf("oldest = %v %v %v", oldest, ok, err)
	}
	if err := s.Prune(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM probe").Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, %v", n, err)
	}
	if s.Retention() != time.Hour {
		t.Fatalf("retention = %v", s.Retention())
	}
}

func TestEmptyDatabaseHasNoOldestAndCompacts(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), File))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok, err := s.Oldest(context.Background()); err != nil || ok {
		t.Fatalf("oldest ok = %v, %v", ok, err)
	}
	if _, err := s.Compact(context.Background(), time.Now(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestCompactNeedsFreeSpaceButStillPrunes(t *testing.T) {
	s, _ := openProbe(t)
	now := time.Now()
	insert(t, s, now.Add(-2*time.Hour))
	_, err := s.Compact(context.Background(), now, func(string) (uint64, error) { return 0, nil })
	if !errors.Is(err, ErrNoSpace) {
		t.Fatalf("err = %v", err)
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM probe").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows = %d, %v", n, err)
	}
}

func TestInvalidTableIsRefused(t *testing.T) {
	for _, tab := range []Table{{"a;b", "ts", time.Hour}, {"a", "ts desc", time.Hour}, {"a", "ts", 0}} {
		if _, err := open(filepath.Join(t.TempDir(), File), []Table{tab}); err == nil {
			t.Errorf("%+v was accepted", tab)
		}
	}
}

func refusedUnchanged(t *testing.T, path string) {
	t.Helper()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	names := func() int { e, _ := os.ReadDir(filepath.Dir(path)); return len(e) }
	_, err = Open(path)
	formatnumtest.Refused(t, err, path)
	formatnumtest.Unchanged(t, path, string(before))
	formatnumtest.Refused(t, CheckFormat(filepath.Dir(path)), path)
	if n := names(); n > 2 { // the file and the lock file the kit keeps
		t.Fatalf("the folder holds %d entries", n)
	}
}

func TestNewerDatabaseIsRefusedUnchanged(t *testing.T) {
	s, path := openProbe(t)
	if _, err := s.db.Exec("INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, 'later', '2099-01-01T00:00:00Z')", schemaVersion+1); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{File + ".lock", File + "-wal", File + "-shm"} {
		_ = os.Remove(filepath.Join(filepath.Dir(path), name))
	}
	refusedUnchanged(t, path)
}

func TestForeignDatabaseIsRefusedUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	kit, err := sqlite.Open(path, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kit.SQL().Exec("CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT); INSERT INTO notes (body) VALUES ('made up')"); err != nil {
		t.Fatal(err)
	}
	if err := kit.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{File + ".lock", File + "-wal", File + "-shm"} {
		_ = os.Remove(path + name[len(File):])
	}
	refusedUnchanged(t, path)
}

func TestLinkIsNeverFollowed(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "other.db")
	if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, File)); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(Path(dir)); err == nil {
		t.Fatal("Open followed a link")
	}
	if err := CheckFormat(dir); err == nil {
		t.Fatal("CheckFormat followed a link")
	}
	if got, _ := os.ReadFile(target); string(got) != "secret" {
		t.Fatalf("the target changed: %q", got)
	}
}

func TestLogOfAnEarlierFileIsNotReplayedIntoANewOne(t *testing.T) {
	dir := t.TempDir()
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.WriteFile(Path(dir)+suffix, []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, _ := os.ReadFile(Path(dir) + "-shm"); string(got) == "stale" {
		t.Fatal("the stale shared memory file was kept")
	}
}

func TestMissingFileIsNoRefusal(t *testing.T) {
	if err := CheckFormat(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

// The backup saves the file and its log of a running instance; put back, they open with what was written last.
func TestACopyOfTheLiveFilesOpensWithTheirData(t *testing.T) {
	s, path := openProbe(t)
	now := time.Now().Truncate(time.Second)
	insert(t, s, now)
	restored := filepath.Join(t.TempDir(), File)
	for _, suffix := range []string{"", "-wal"} {
		b, err := os.ReadFile(path + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(restored+suffix, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := open(restored, probe)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if at, ok, err := r.Oldest(context.Background()); err != nil || !ok || !at.Equal(now) {
		t.Fatalf("oldest = %v, %v, %v", at, ok, err)
	}
}

// A file of the first format holds no table of its own. The migration adds the tables of the container metrics
// with their retention and leaves the file marked as this store's.
func TestDatabaseOfTheFirstFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	first, err := fs.ReadFile(migrationFiles, "migrations/0001_runtime.sql")
	if err != nil {
		t.Fatal(err)
	}
	kit, err := sqlite.Open(path, sqlite.Options{Migrations: fstest.MapFS{"0001_runtime.sql": {Data: first}}, Label: "runtime"})
	if err != nil {
		t.Fatal(err)
	}
	if err := kit.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version, id int
	if err := s.db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version = %d, %v", version, err)
	}
	if err := s.db.QueryRow("PRAGMA application_id").Scan(&id); err != nil || id != applicationID {
		t.Fatalf("application_id = %d, %v", id, err)
	}
	for _, tab := range Tables {
		var n int
		if err := s.db.QueryRow("SELECT count(*) FROM " + tab.Name).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d rows, %v", tab.Name, n, err)
		}
	}
	if err := CheckFormat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}

// A file of the second format has the container metrics. The migration adds the table of the warnings about the
// limits and keeps what the file holds.
func TestDatabaseOfTheSecondFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_runtime.sql", "0002_container_metrics.sql"} {
		b, err := fs.ReadFile(migrationFiles, "migrations/"+n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: b}
	}
	kit, err := sqlite.Open(path, sqlite.Options{Migrations: old, Label: "runtime"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kit.SQL().Exec(`INSERT INTO container_metrics_hour VALUES (3600, 's', 'c', '', 1, 0, 1, 1, 1, 1, NULL, NULL, NULL, NULL, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0)`); err != nil {
		t.Fatal(err)
	}
	if err := kit.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version, hours, notices int
	if err := s.db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version = %d, %v", version, err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM container_metrics_hour").Scan(&hours); err != nil || hours != 1 {
		t.Fatalf("hours = %d, %v", hours, err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM limit_notices").Scan(&notices); err != nil || notices != 0 {
		t.Fatalf("notices = %d, %v", notices, err)
	}
}

// A file of the third format has the warnings about the limits. The migration adds the tables of the failures and
// keeps what the file holds.
func TestDatabaseOfTheThirdFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_runtime.sql", "0002_container_metrics.sql", "0003_limit_notices.sql"} {
		b, err := fs.ReadFile(migrationFiles, "migrations/"+n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: b}
	}
	kit, err := sqlite.Open(path, sqlite.Options{Migrations: old, Label: "runtime"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kit.SQL().Exec(`INSERT INTO limit_notices VALUES ('s', 'c', 'pids', 64, 3600)`); err != nil {
		t.Fatal(err)
	}
	if err := kit.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version, notices, rows int
	if err := s.db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version = %d, %v", version, err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM limit_notices").Scan(&notices); err != nil || notices != 1 {
		t.Fatalf("notices = %d, %v", notices, err)
	}
	if err := s.db.QueryRow("SELECT (SELECT count(*) FROM container_failures) + (SELECT count(*) FROM container_repairs)").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows = %d, %v", rows, err)
	}
}

// A file of the fourth format has the failures. The migration adds the table of the patterns and keeps what the file
// holds.
func TestDatabaseOfTheFourthFormatIsMigrated(t *testing.T) {
	path := filepath.Join(t.TempDir(), File)
	old := fstest.MapFS{}
	for _, n := range []string{"0001_runtime.sql", "0002_container_metrics.sql", "0003_limit_notices.sql", "0004_container_failures.sql"} {
		b, err := fs.ReadFile(migrationFiles, "migrations/"+n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: b}
	}
	kit, err := sqlite.Open(path, sqlite.Options{Migrations: old, Label: "runtime"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kit.SQL().Exec(`INSERT INTO container_failures VALUES (3600, 's', 'c')`); err != nil {
		t.Fatal(err)
	}
	if err := kit.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version, failures, rows int
	if err := s.db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version = %d, %v", version, err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM container_failures").Scan(&failures); err != nil || failures != 1 {
		t.Fatalf("failures = %d, %v", failures, err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM container_patterns").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows = %d, %v", rows, err)
	}
}

func TestRetentionOfATableChangesWhileTheStoreRuns(t *testing.T) {
	s, _ := openProbe(t)
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	insert(t, s, now.Add(-30*time.Minute))
	if err := s.SetKeep("probe", 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	if s.Retention() != 10*time.Minute {
		t.Fatalf("retention = %v", s.Retention())
	}
	if err := s.Prune(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM probe").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows = %d, %v", n, err)
	}
	if s.SetKeep("probe", 0) == nil || s.SetKeep("nothing", time.Hour) == nil {
		t.Fatal("a bad change was accepted")
	}
}
