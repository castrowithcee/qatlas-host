package failurehistory

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	patternTable = "container_patterns"
	// PatternSpan is the time in which the failures of a pattern lie. A pattern ends after the same time without
	// a failure.
	PatternSpan = 7 * 24 * time.Hour
	// patternDays is on how many different days a container has to fail at the same time of day.
	patternDays = 3
	// patternSlack is how far a failure may lie from the usual time of day.
	patternSlack = 30 * time.Minute
	day          = 24 * time.Hour
)

// Pattern is a container that fails again and again at the same time of day. Usual is the time of one of the
// failures, Reported when its failures were reported last.
type Pattern struct {
	Container
	Usual, Reported time.Time
}

// daysFrom returns how many whole days t lies from ref, and whether it has the same time of day within
// patternSlack. Counted from ref rather than by the calendar, so a pattern around midnight is one.
func daysFrom(ref, t time.Time) (int, bool) {
	d := t.Sub(ref)
	n := d.Round(day)
	return int(n / day), (d - n).Abs() <= patternSlack
}

// SameTime tells whether t has the usual time of day.
func (p Pattern) SameTime(t time.Time) bool {
	_, same := daysFrom(p.Usual, t)
	return same
}

// Recurring looks for failures at the same time of day on at least patternDays different days, and returns one
// that has such others around it.
func Recurring(failures []time.Time) (usual time.Time, ok bool) {
	for _, ref := range failures {
		days := map[int]bool{}
		for _, t := range failures {
			if n, same := daysFrom(ref, t); same {
				days[n] = true
			}
		}
		if len(days) >= patternDays {
			return ref, true
		}
	}
	return time.Time{}, false
}

// Failures returns when the container failed after after, the oldest first.
func (s *Store) Failures(ctx context.Context, c Container, after time.Time) (_ []time.Time, err error) {
	rs, err := s.db.QueryContext(ctx, "SELECT ts FROM "+failureTable+" WHERE stack = ? AND container = ? AND ts > ? ORDER BY ts",
		c.Stack, c.Name, after.UTC().Unix())
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", failureTable, err)
	}
	defer func() { err = errors.Join(err, rs.Close()) }()
	var out []time.Time
	for rs.Next() {
		var ts int64
		if err := rs.Scan(&ts); err != nil {
			return nil, err
		}
		out = append(out, time.Unix(ts, 0).UTC())
	}
	return out, rs.Err()
}

// Patterns returns the patterns that were reported and have not ended, by stack and container.
func (s *Store) Patterns(ctx context.Context) (_ []Pattern, err error) {
	rs, err := s.db.QueryContext(ctx, "SELECT stack, container, usual, reported FROM "+patternTable+" ORDER BY stack, container")
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", patternTable, err)
	}
	defer func() { err = errors.Join(err, rs.Close()) }()
	var out []Pattern
	for rs.Next() {
		var p Pattern
		var usual, reported int64
		if err := rs.Scan(&p.Stack, &p.Name, &usual, &reported); err != nil {
			return nil, err
		}
		p.Usual, p.Reported = time.Unix(usual, 0).UTC(), time.Unix(reported, 0).UTC()
		out = append(out, p)
	}
	return out, rs.Err()
}

// SetPattern stores a pattern, or when the failures of a stored one were reported.
func (s *Store) SetPattern(ctx context.Context, p Pattern) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO "+patternTable+" (stack, container, usual, reported) VALUES (?, ?, ?, ?)",
		p.Stack, p.Name, p.Usual.UTC().Unix(), p.Reported.UTC().Unix())
	return err
}

// EndPattern deletes the pattern of a container.
func (s *Store) EndPattern(ctx context.Context, c Container) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM "+patternTable+" WHERE stack = ? AND container = ?", c.Stack, c.Name)
	return err
}
