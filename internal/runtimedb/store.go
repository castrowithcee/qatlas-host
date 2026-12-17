// Package runtimedb is the SQLite database of one deploy instance for its runtime data. It lies in the state
// folder of the instance, has a format number and migrations, and applies a retention to each table that
// registers one. Tables are added by a migration file and an entry in Tables.
package runtimedb

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/sqlite"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// File is the name of the database inside the state folder of an instance.
const File = "runtime.db"

//go:embed migrations/*.sql
var migrationFiles embed.FS

// schemaVersion is the number of embedded migrations and so the format number of the file.
const schemaVersion = 5

// Table is the retention of one table: rows whose time column is older than Keep are deleted. The time column
// holds UTC unix seconds.
type Table struct {
	Name, TimeColumn string
	Keep             time.Duration
}

// Tables are the tables with a retention. A new table adds its entry here next to its migration. The retention of
// a table may be changed while the store runs, see SetKeep.
var Tables = []Table{
	{Name: "container_metrics_raw", TimeColumn: "ts", Keep: 48 * time.Hour},
	{Name: "container_metrics_hour", TimeColumn: "hour", Keep: 90 * 24 * time.Hour},
	{Name: "limit_notices", TimeColumn: "ts", Keep: 7 * 24 * time.Hour},
	{Name: "container_failures", TimeColumn: "ts", Keep: 30 * 24 * time.Hour},
	{Name: "container_repairs", TimeColumn: "ts", Keep: 30 * 24 * time.Hour},
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Store is an open runtime database. It is safe for concurrent use.
type Store struct {
	path   string
	db     *sql.DB
	kit    *sqlite.DB
	mu     sync.RWMutex // guards the retentions in tables
	tables []Table
}

// DB is the database for the package that owns a table. It is safe for concurrent use.
func (s *Store) DB() *sql.DB { return s.db }

// SetKeep changes the retention of the registered table name; the next Prune applies it.
func (s *Store) SetKeep(name string, keep time.Duration) error {
	if keep <= 0 {
		return errors.New("runtime database: the retention must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.tables {
		if s.tables[i].Name == name {
			s.tables[i].Keep = keep
			return nil
		}
	}
	return fmt.Errorf("runtime database: no table %q", name)
}

// retentions returns a copy of the tables with their current retention.
func (s *Store) retentions() []Table {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Table(nil), s.tables...)
}

// Path is the database of the instance whose state folder is stateDir.
func Path(stateDir string) string { return filepath.Join(stateDir, File) }

// Open opens or creates the database at path with the retention of Tables. A file that is not this store's, or
// that a newer version wrote, is refused with a *formatnum.Error and not changed. A link is never followed.
func Open(path string) (*Store, error) { return open(path, Tables) }

func open(path string, tables []Table) (*Store, error) {
	for _, t := range tables {
		if !identifier.MatchString(t.Name) || !identifier.MatchString(t.TimeColumn) || t.Keep <= 0 {
			return nil, fmt.Errorf("runtime database: table %q needs a plain name, a time column and a positive retention", t.Name)
		}
	}
	if err := prepare(path); err != nil {
		return nil, err
	}
	if err := checkOwn(path); err != nil {
		return nil, err
	}
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	// The backup before a migration must not land in the folder "backups" of the stack backups.
	kit, err := sqlite.Open(path, sqlite.Options{Migrations: migrations, Label: "runtime",
		BackupDir: filepath.Join(filepath.Dir(path), File+"-backups")})
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code == output.CodeConfigInvalid {
			// The kit only reports a history it cannot match to its migrations; for a file of ours that
			// is one a newer version wrote.
			return nil, &formatnum.Error{File: path, Field: "schema_migrations", Found: schemaVersion + 1, Present: true, Expected: schemaVersion}
		}
		return nil, fmt.Errorf("open the runtime database: %w", err)
	}
	return &Store{path: path, db: kit.SQL(), kit: kit, tables: append([]Table(nil), tables...)}, nil
}

// prepare refuses a link or another file that is no regular file, because the state folder of a rootless
// instance belongs to its user. A missing or empty database loses a log and shared memory file that an earlier
// file left: SQLite would replay them into the new file.
func prepare(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return notRegular(path)
	case info.Size() > 0:
		return nil
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func notRegular(path string) error {
	return &fs.PathError{Op: "open", Path: path, Err: errors.New("not a regular file, links are not followed")}
}

// Close closes the database.
func (s *Store) Close() error { return s.kit.Close() }

// Prune deletes the rows of each table that are older than its retention at now.
func (s *Store) Prune(ctx context.Context, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range s.retentions() {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t.Name+" WHERE "+t.TimeColumn+" < ?", now.Add(-t.Keep).UTC().Unix()); err != nil {
			return fmt.Errorf("prune %s: %w", t.Name, err)
		}
	}
	return tx.Commit()
}

// Retention is the longest retention of any table, zero without a table.
func (s *Store) Retention() time.Duration {
	var longest time.Duration
	for _, t := range s.retentions() {
		longest = max(longest, t.Keep)
	}
	return longest
}
