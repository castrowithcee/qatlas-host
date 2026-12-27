package securitystore

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	// MaxOpenTraceFindings bounds the open findings a list returns, the newest first.
	MaxOpenTraceFindings = 1000
	// MaxGoneTraces bounds the traces kept that are no longer there, against a flood of changing files. Open findings
	// go last.
	MaxGoneTraces = 10000
)

// Trace is one way a program runs again by itself or with the rights of root, as the watch saw it.
type Trace struct {
	// Key names the trace with its content, so a changed file is another trace.
	Key                      string
	Kind, Path, User, Target string
	// Unexplained says that nothing known brought it; only such a new one is a finding.
	Unexplained bool
}

// TraceFinding is a trace that was new and unexplained and that no administrator has accepted yet.
type TraceFinding struct {
	ID                       int64
	Time                     time.Time
	Kind, Path, User, Target string
	// Gone says that the trace is no longer on the host.
	Gone bool
}

// SyncTraces stores what a look saw and returns the new findings. With quiet, the first look, none is a finding.
// A known trace that was not seen is marked gone, unless missed says that the look cannot tell.
func (s *Store) SyncTraces(ctx context.Context, now time.Time, seen []Trace, missed func(key string) bool, quiet bool) ([]TraceFinding, error) {
	return s.sync(ctx, now, false, seen, missed, quiet)
}

// sync is SyncTraces for the traces or, with programs, for the programs that differ from their packages; each leaves the
// others alone.
func (s *Store) sync(ctx context.Context, now time.Time, programs bool, seen []Trace, missed func(key string) bool, quiet bool) ([]TraceFinding, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	gone, err := traceKeys(ctx, tx, programs)
	if err != nil {
		return nil, err
	}
	added, present, err := addTraces(ctx, tx, now, seen, gone, quiet)
	if err != nil {
		return nil, err
	}
	for key, wasGone := range gone {
		if !wasGone && !present[key] && !missed(key) {
			if _, err := tx.ExecContext(ctx, "UPDATE trace SET gone_at = ? WHERE key = ?", now.Unix(), key); err != nil {
				return nil, err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM trace WHERE id IN (SELECT id FROM trace WHERE gone_at IS NOT NULL
		ORDER BY (finding = 1 AND known_at IS NULL) DESC, gone_at DESC, id DESC LIMIT -1 OFFSET ?)`, MaxGoneTraces); err != nil {
		return nil, err
	}
	return added, tx.Commit()
}

// addTraces inserts the traces not stored yet and takes back the gone mark of those that returned. gone are the stored
// keys. It returns the new findings and the keys seen.
func addTraces(ctx context.Context, tx *sql.Tx, now time.Time, seen []Trace, gone map[string]bool, quiet bool) ([]TraceFinding, map[string]bool, error) {
	var added []TraceFinding
	present := map[string]bool{}
	for _, t := range seen {
		if present[t.Key] {
			continue
		}
		present[t.Key] = true
		if wasGone, known := gone[t.Key]; known {
			if wasGone {
				if _, err := tx.ExecContext(ctx, "UPDATE trace SET gone_at = NULL WHERE key = ?", t.Key); err != nil {
					return nil, nil, err
				}
			}
			continue
		}
		finding := t.Unexplained && !quiet
		res, err := tx.ExecContext(ctx, "INSERT INTO trace (key, ts, kind, path, user, target, finding) VALUES (?, ?, ?, ?, ?, ?, ?)",
			t.Key, now.Unix(), t.Kind, t.Path, t.User, t.Target, finding)
		if err != nil {
			return nil, nil, err
		}
		if finding {
			id, err := res.LastInsertId()
			if err != nil {
				return nil, nil, err
			}
			added = append(added, TraceFinding{ID: id, Time: now, Kind: t.Kind, Path: t.Path, User: t.User, Target: t.Target})
		}
	}
	return added, present, nil
}

// traceKeys returns the stored keys of one of the two groups and whether each is gone.
func traceKeys(ctx context.Context, tx *sql.Tx, programs bool) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT key, gone_at IS NOT NULL FROM trace WHERE (kind = ?) = ?", kindProgram, programs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		var gone bool
		if err := rows.Scan(&key, &gone); err != nil {
			return nil, err
		}
		out[key] = gone
	}
	return out, rows.Err()
}

// OpenTraceFindings returns the findings of traces nobody accepted, newest first.
func (s *Store) OpenTraceFindings(ctx context.Context) ([]TraceFinding, error) {
	return s.openFindings(ctx, false)
}

// openFindings lists one of the two groups on its own, so that a flood in one does not hide the other.
func (s *Store) openFindings(ctx context.Context, programs bool) ([]TraceFinding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, ts, kind, path, user, target, gone_at IS NOT NULL FROM trace
		WHERE finding = 1 AND known_at IS NULL AND (kind = ?) = ? ORDER BY id DESC LIMIT ?`, kindProgram, programs, MaxOpenTraceFindings)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TraceFinding{}
	for rows.Next() {
		var f TraceFinding
		var ts int64
		if err := rows.Scan(&f.ID, &ts, &f.Kind, &f.Path, &f.User, &f.Target, &f.Gone); err != nil {
			return nil, err
		}
		f.Time = time.Unix(ts, 0).UTC()
		out = append(out, f)
	}
	return out, rows.Err()
}

// ErrNoTraceFinding is the answer for an ID without an open finding.
var ErrNoTraceFinding = errors.New("no open finding with this ID")

// AcceptTrace marks the open finding id as known, for this content of the file only. One that is gone is forgotten
// instead: it was removed, so it is a finding again when it returns. The caller checks that the person may do so.
func (s *Store) AcceptTrace(ctx context.Context, id int64, at time.Time) error {
	const open = " WHERE id = ? AND finding = 1 AND known_at IS NULL"
	gone, err := s.db.ExecContext(ctx, "DELETE FROM trace"+open+" AND gone_at IS NOT NULL", id)
	if err != nil {
		return err
	}
	if n, err := gone.RowsAffected(); err != nil || n > 0 {
		return err
	}
	res, err := s.db.ExecContext(ctx, "UPDATE trace SET known_at = ?"+open, at.Unix(), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNoTraceFinding
	}
	return err
}
