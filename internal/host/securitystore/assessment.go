package securitystore

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

// Finding is a finding of the security assessment as the store keeps it: ID is the stable ID of the assessment,
// Check the check that found it. GoneAt is zero while it is open.
type Finding struct {
	ID, Check, Urgency, Subject, Why string
	FirstSeen, GoneAt                time.Time
}

// KindCount is the number of anomalies of one kind.
type KindCount struct {
	Kind  string
	Count int
}

// Assessed records an assessment made at: its open findings and its score. A finding that was not open is opened, an
// open one that is not found any more goes away, unless its check is not in checked, since a check that could not
// say this time does not tell that it is gone, and unless it is in accepted: an accepted finding is still there, not
// fixed, but it never opens a row. An open finding keeps its row and takes the new text. It returns the opened and the
// gone findings.
func (s *Store) Assessed(ctx context.Context, at time.Time, score int, open []Finding, accepted, checked []string) (opened, gone []Finding, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	stored, err := openFindings(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	for _, f := range open {
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		if _, ok := stored[f.ID]; ok {
			_, err = tx.ExecContext(ctx, "UPDATE finding SET check_id = ?, urgency = ?, subject = ?, why = ? WHERE finding = ? AND gone_at IS NULL",
				f.Check, f.Urgency, f.Subject, f.Why, f.ID)
		} else {
			f.FirstSeen, f.GoneAt = at, time.Time{}
			opened = append(opened, f)
			_, err = tx.ExecContext(ctx, "INSERT INTO finding (finding, check_id, urgency, subject, why, first_seen) VALUES (?, ?, ?, ?, ?, ?)",
				f.ID, f.Check, f.Urgency, f.Subject, f.Why, at.Unix())
		}
		if err != nil {
			return nil, nil, err
		}
	}
	for id, f := range stored {
		if seen[id] || slices.Contains(accepted, id) || !slices.Contains(checked, f.Check) {
			continue
		}
		f.GoneAt = at
		gone = append(gone, f)
		if _, err := tx.ExecContext(ctx, "UPDATE finding SET gone_at = ? WHERE finding = ? AND gone_at IS NULL", at.Unix(), id); err != nil {
			return nil, nil, err
		}
	}
	slices.SortFunc(gone, func(a, b Finding) int { return strings.Compare(a.ID, b.ID) })
	if _, err := tx.ExecContext(ctx, `INSERT INTO score (day, ts, value) VALUES (?, ?, ?)
		ON CONFLICT (day) DO UPDATE SET ts = excluded.ts, value = excluded.value WHERE excluded.ts >= score.ts`,
		at.Unix()/secondsDay, at.Unix(), score); err != nil {
		return nil, nil, err
	}
	return opened, gone, tx.Commit()
}

const secondsDay = 24 * 60 * 60

func openFindings(ctx context.Context, tx *sql.Tx) (map[string]Finding, error) {
	rows, err := tx.QueryContext(ctx, "SELECT finding, check_id, urgency, subject, why, first_seen FROM finding WHERE gone_at IS NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Finding{}
	for rows.Next() {
		var f Finding
		var first int64
		if err := rows.Scan(&f.ID, &f.Check, &f.Urgency, &f.Subject, &f.Why, &first); err != nil {
			return nil, err
		}
		f.FirstSeen = time.Unix(first, 0).UTC()
		out[f.ID] = f
	}
	return out, rows.Err()
}

// FindingChanges returns the findings that were opened and those that went away after from and up to to, each in
// time order. A finding that came and went in the time is in both.
func (s *Store) FindingChanges(ctx context.Context, from, to time.Time) (opened, gone []Finding, err error) {
	if opened, err = s.findings(ctx, "first_seen", from, to); err != nil {
		return nil, nil, err
	}
	gone, err = s.findings(ctx, "gone_at", from, to)
	return opened, gone, err
}

// findings reads the findings whose column col, first_seen or gone_at, lies after from and up to to.
func (s *Store) findings(ctx context.Context, col string, from, to time.Time) ([]Finding, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT finding, check_id, urgency, subject, why, first_seen, gone_at FROM finding WHERE "+
		col+" > ? AND "+col+" <= ? ORDER BY "+col+", id", from.Unix(), to.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Finding
	for rows.Next() {
		var f Finding
		var first int64
		var gone sql.NullInt64
		if err := rows.Scan(&f.ID, &f.Check, &f.Urgency, &f.Subject, &f.Why, &first, &gone); err != nil {
			return nil, err
		}
		f.FirstSeen = time.Unix(first, 0).UTC()
		if gone.Valid {
			f.GoneAt = time.Unix(gone.Int64, 0).UTC()
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Scores returns for each of ends, in their order, the last stored score at or before it; an end before the first
// score is left out.
func (s *Store) Scores(ctx context.Context, ends []time.Time) ([]int, error) {
	var out []int
	for _, end := range ends {
		var v int
		err := s.db.QueryRowContext(ctx, "SELECT value FROM score WHERE ts <= ? ORDER BY ts DESC LIMIT 1", end.Unix()).Scan(&v)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Between returns the anomalies after from and up to to: their number by kind, sorted by kind, and the last limit
// of them in time order.
func (s *Store) Between(ctx context.Context, from, to time.Time, limit int) ([]KindCount, []Anomaly, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT kind, COUNT(*) FROM anomaly WHERE ts > ? AND ts <= ? GROUP BY kind ORDER BY kind", from.Unix(), to.Unix())
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var counts []KindCount
	for rows.Next() {
		var c KindCount
		if err := rows.Scan(&c.Kind, &c.Count); err != nil {
			return nil, nil, err
		}
		counts = append(counts, c)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	recent, err := s.lastAnomalies(ctx, from, to, limit)
	return counts, recent, err
}

func (s *Store) lastAnomalies(ctx context.Context, from, to time.Time, limit int) ([]Anomaly, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, ts, kind, user, address, detail, count FROM anomaly WHERE ts > ? AND ts <= ? ORDER BY ts DESC, id DESC LIMIT ?",
		from.Unix(), to.Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Anomaly
	for rows.Next() {
		var a Anomaly
		var ts int64
		if err := rows.Scan(&a.ID, &ts, &a.Kind, &a.User, &a.Address, &a.Detail, &a.Count); err != nil {
			return nil, err
		}
		a.Time = time.Unix(ts, 0).UTC()
		out = append(out, a)
	}
	slices.Reverse(out)
	return out, rows.Err()
}
