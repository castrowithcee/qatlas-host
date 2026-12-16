// Package failurehistory keeps when the containers of a deploy instance failed, which of them fail again and again
// at the same time of day, and when qhost restarted them to repair a failure, in the runtime database of the instance.
package failurehistory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

const (
	failureTable = "container_failures"
	repairTable  = "container_repairs"
)

// Container names a container by its stack and its name, which a recreate keeps.
type Container struct{ Stack, Name string }

// Store reads and writes the history. It is safe for concurrent use.
type Store struct{ db *sql.DB }

// New returns the history in the runtime database.
func New(rt *runtimedb.Store) *Store { return &Store{db: rt.DB()} }

// AddFailures records that the containers of stack failed at at.
func (s *Store) AddFailures(ctx context.Context, at time.Time, stack string, containers []string) error {
	return s.add(ctx, failureTable, at, stack, containers)
}

// AddRestarts records that qhost restarted the containers of stack at at to repair a failure.
func (s *Store) AddRestarts(ctx context.Context, at time.Time, stack string, containers []string) error {
	return s.add(ctx, repairTable, at, stack, containers)
}

func (s *Store) add(ctx context.Context, table string, at time.Time, stack string, containers []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, c := range containers {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO "+table+" (ts, stack, container) VALUES (?, ?, ?)",
			at.UTC().Unix(), stack, c); err != nil {
			return fmt.Errorf("store %s: %w", table, err)
		}
	}
	return tx.Commit()
}

// Restarts counts the restarts by qhost since since; a container without one is not in the result.
func (s *Store) Restarts(ctx context.Context, since time.Time) (_ map[Container]int, err error) {
	rs, err := s.db.QueryContext(ctx, "SELECT stack, container, count(*) FROM "+repairTable+" WHERE ts >= ? GROUP BY stack, container",
		since.UTC().Unix())
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", repairTable, err)
	}
	defer func() { err = errors.Join(err, rs.Close()) }()
	out := map[Container]int{}
	for rs.Next() {
		var c Container
		var n int
		if err := rs.Scan(&c.Stack, &c.Name, &n); err != nil {
			return nil, err
		}
		out[c] = n
	}
	return out, rs.Err()
}

// Forget deletes the history of a stack that was removed.
func (s *Store) Forget(ctx context.Context, stack string) error {
	for _, t := range []string{failureTable, repairTable, patternTable} {
		if _, err := s.db.ExecContext(ctx, "DELETE FROM "+t+" WHERE stack = ?", stack); err != nil {
			return fmt.Errorf("forget %s: %w", t, err)
		}
	}
	return nil
}
