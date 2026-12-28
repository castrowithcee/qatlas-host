package securitystore

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Meta returns a counter of the watch and whether it is set.
func (s *Store) Meta(ctx context.Context, key string) (int64, bool, error) {
	var v int64
	err := s.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return v, err == nil, err
}

// SetMeta sets a counter of the watch.
func (s *Store) SetMeta(ctx context.Context, key string, value int64) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// Origin tells whether the address was seen and whether it is known.
func (s *Store) Origin(ctx context.Context, address string) (seen, known bool, err error) {
	var k int
	err = s.db.QueryRowContext(ctx, "SELECT known FROM origin WHERE address = ?", address).Scan(&k)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return err == nil, k == 1, err
}

// KnownOrigins returns the addresses of the known origins.
func (s *Store) KnownOrigins(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT address FROM origin WHERE known = 1 ORDER BY address")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SeeOrigin records a login from the address at the time: a new origin gets known, an old one keeps its state.
func (s *Store) SeeOrigin(ctx context.Context, address string, at time.Time, known bool) error {
	k := 0
	if known {
		k = 1
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO origin (address, known, first_seen, last_seen) VALUES (?, ?, ?, ?)
		ON CONFLICT (address) DO UPDATE SET last_seen = MAX(last_seen, excluded.last_seen)`, address, k, at.Unix(), at.Unix())
	return err
}

// MarkKnown makes the origin known, also one that was never seen, and reports whether that changed anything.
func (s *Store) MarkKnown(ctx context.Context, address string, at time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO origin (address, known, first_seen, last_seen) VALUES (?, 1, ?, ?)
		ON CONFLICT (address) DO UPDATE SET known = 1 WHERE known = 0`, address, at.Unix(), at.Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Items returns the stored items of a kind of state.
func (s *Store) Items(ctx context.Context, kind string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT item FROM state WHERE kind = ?", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var item string
		if err := rows.Scan(&item); err != nil {
			return nil, err
		}
		out[item] = true
	}
	return out, rows.Err()
}

// SetItems adds the items of a kind and removes the others in drop, in one transaction.
func (s *Store) SetItems(ctx context.Context, kind string, add, drop []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, item := range add {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO state (kind, item) VALUES (?, ?)", kind, item); err != nil {
			return err
		}
	}
	for _, item := range drop {
		if _, err := tx.ExecContext(ctx, "DELETE FROM state WHERE kind = ? AND item = ?", kind, item); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Add stores an anomaly and returns it with its ID.
func (s *Store) Add(ctx context.Context, a Anomaly) (Anomaly, error) {
	res, err := s.db.ExecContext(ctx, "INSERT INTO anomaly (ts, kind, user, address, detail, count) VALUES (?, ?, ?, ?, ?, ?)",
		a.Time.Unix(), a.Kind, a.User, a.Address, a.Detail, a.Count)
	if err != nil {
		return a, err
	}
	a.ID, err = res.LastInsertId()
	return a, err
}

// Recent returns up to limit anomalies, newest first, each with whether its origin is known now.
func (s *Store) Recent(ctx context.Context, limit int) ([]Anomaly, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.ts, a.kind, a.user, a.address, a.detail, a.count, COALESCE(o.known, 0)
		FROM anomaly a LEFT JOIN origin o ON o.address = a.address AND a.kind = 'login-new-origin'
		ORDER BY a.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Anomaly{}
	for rows.Next() {
		var a Anomaly
		var ts int64
		var known int
		if err := rows.Scan(&a.ID, &ts, &a.Kind, &a.User, &a.Address, &a.Detail, &a.Count, &known); err != nil {
			return nil, err
		}
		a.Time, a.Known = time.Unix(ts, 0).UTC(), known == 1
		out = append(out, a)
	}
	return out, rows.Err()
}
