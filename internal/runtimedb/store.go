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
const schemaVersion = 1

// Table is the retention of one table: rows whose time column is older than Keep are deleted. The time column
// holds UTC unix seconds.
type Table struct {
	Name, TimeColumn string
	Keep             time.Duration
}

// Tables are the tables with a retention. A new table adds its entry here next to its migration.
var Tables []Table

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Store is an open runtime database. It is safe for concurrent use.
type Store struct {
	path   string
	db     *sql.DB
	kit    *sqlite.DB
	tables []Table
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
	return &Store{path: path, db: kit.SQL(), kit: kit, tables: tables}, nil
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
	for _, t := range s.tables {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t.Name+" WHERE "+t.TimeColumn+" < ?", now.Add(-t.Keep).UTC().Unix()); err != nil {
			return fmt.Errorf("prune %s: %w", t.Name, err)
		}
	}
	return tx.Commit()
}

// Retention is the longest retention of any table, zero without a table.
func (s *Store) Retention() time.Duration {
	var longest time.Duration
	for _, t := range s.tables {
		longest = max(longest, t.Keep)
	}
	return longest
}
