// Package securitystore keeps what the security watch of the host service needs between two looks, in its own
// SQLite database: the origins of logins, the last seen administrators, SSH keys and open ports, the history of the
// anomalies and of the bans of the blocking tools, the failed logins of the last day, the suspicions of a break-in
// with the countermeasures proposed for them, the traces of programs that run again by themselves, the programs that
// differ from their packages, and the findings and the daily score of the security assessment, the history with a
// retention. The host service is its only writer.
package securitystore

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/sqlite"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// schemaVersion is the number of embedded migrations and so the format number of the file.
const schemaVersion = 7

// File is the database inside the state directory of the host service.
const File = "security.db"

// Retention is how long the history of the anomalies, the bans that ended, the findings that went away and the score
// are kept. Origins, the last seen state, the open bans and the open findings are kept as long as they hold, since one
// that aged out would be reported as new again. Open suspicions stay until they are cleared, cleared ones as long as
// the history; failed logins are kept for FailureRetention. Traces
// that are gone are kept as long as the history, open findings until they are accepted.
const Retention = 90 * 24 * time.Hour

// The kinds of an anomaly.
const (
	KindLoginNewOrigin = "login-new-origin"
	KindLoginRoot      = "login-root"
	KindLoginFailures  = "login-failures"
	KindAdminAdded     = "admin-added"
	KindSSHKeyAdded    = "ssh-key-added"
	KindPortOpened     = "port-opened"
)

// Anomaly is one thing the watch reported. Unused fields are empty. Detail is the key fingerprint of
// KindSSHKeyAdded and the protocol and port of KindPortOpened; Count the failed attempts of KindLoginFailures.
type Anomaly struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	User    string    `json:"user,omitempty"`
	Address string    `json:"address,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	Count   int       `json:"count,omitempty"`
	// Known is read, not stored: the origin of the anomaly is known now.
	Known bool `json:"known,omitempty"`
}

// Store is an open database. It is safe for concurrent use.
type Store struct {
	path string
	db   *sql.DB
	kit  *sqlite.DB
}

// Open opens or creates the database at path. A file a newer version wrote is refused with a *formatnum.Error
// and not changed.
// shortcut: no check that an existing file is this store's, the path is inside the private state directory,
// add the application_id check of the usage history if another program may ever write there.
func Open(path string) (*Store, error) {
	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	kit, err := sqlite.Open(path, sqlite.Options{Migrations: migrations, Label: "security watch"})
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code == output.CodeConfigInvalid {
			return nil, &formatnum.Error{File: path, Field: "schema_migrations", Found: schemaVersion + 1, Present: true, Expected: schemaVersion}
		}
		return nil, fmt.Errorf("open the security store: %w", err)
	}
	return &Store{path: path, db: kit.SQL(), kit: kit}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.kit.Close() }

// Size is the size of the database file with its write-ahead log.
func (s *Store) Size() (int64, error) {
	var total int64
	for _, p := range []string{s.path, s.path + "-wal"} {
		info, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, err
		}
		total += info.Size()
	}
	return total, nil
}

// Oldest is the time of the oldest anomaly; ok is false without one.
func (s *Store) Oldest(ctx context.Context) (t time.Time, ok bool, err error) {
	var ts sql.NullInt64
	if err = s.db.QueryRowContext(ctx, "SELECT MIN(ts) FROM anomaly").Scan(&ts); err != nil || !ts.Valid {
		return time.Time{}, false, err
	}
	return time.Unix(ts.Int64, 0).UTC(), true, nil
}

// Prune deletes what the retention at now no longer keeps.
func (s *Store) Prune(ctx context.Context, now time.Time) error {
	cut := now.Add(-Retention).Unix()
	for _, q := range []string{"DELETE FROM anomaly WHERE ts < ?", "DELETE FROM finding WHERE gone_at < ?", "DELETE FROM score WHERE ts < ?", "DELETE FROM ban WHERE gone_at < ?", "DELETE FROM suspicion WHERE cleared_at < ?",
		"DELETE FROM trace WHERE gone_at < ? AND (finding = 0 OR known_at IS NOT NULL)"} {
		if _, err := s.db.ExecContext(ctx, q, cut); err != nil {
			return err
		}
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM countermeasure WHERE suspicion NOT IN (SELECT id FROM suspicion)"); err != nil {
		return err
	}
	return s.pruneFailures(ctx, now)
}

// Compact applies the retention at once, folds the log into the file and returns the bytes freed.
func (s *Store) Compact(ctx context.Context, now time.Time) (int64, error) {
	before, err := s.Size()
	if err != nil {
		return 0, err
	}
	if err := s.Prune(ctx, now); err != nil {
		return 0, err
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return 0, fmt.Errorf("compact the security store: %w", err)
	}
	_ = s.kit.Checkpoint()
	after, err := s.Size()
	return before - after, err
}
