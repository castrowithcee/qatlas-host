package securitystore

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// NotProposable is the Proposal of a countermeasure that its action does not take, such as for an account that is no
// local user.
const NotProposable = "-"

// Countermeasure is a change of the host that qhost proposes once for a suspicion.
type Countermeasure struct {
	ID        int64
	Suspicion int64
	Action    string
	Args      []string
	// Proposal is the ID of the proposal, empty while it waits to be made, NotProposable, or what Reacted returns.
	Proposal string
}

const reactedPrefix = "reacted "

// Reacted is the Proposal of a countermeasure that qhost took by itself: its entry in the journal of the host changes and,
// for a block, its end.
func Reacted(journalID string, until time.Time) string {
	end := int64(0)
	if !until.IsZero() {
		end = until.Unix()
	}
	return reactedPrefix + journalID + " " + strconv.FormatInt(end, 10)
}

// Reaction takes what Reacted wrote apart; ok is false for a countermeasure qhost did not take by itself.
func (c Countermeasure) Reaction() (journalID string, until time.Time, ok bool) {
	rest, ok := strings.CutPrefix(c.Proposal, reactedPrefix)
	if !ok {
		return "", time.Time{}, false
	}
	journalID, end, _ := strings.Cut(rest, " ")
	if n, err := strconv.ParseInt(end, 10, 64); err == nil && n > 0 {
		until = time.Unix(n, 0).UTC()
	}
	return journalID, until, true
}

// FollowSuspicion takes the session of a further login of the account and address of x over into their open suspicion.
// It reports the ID of that suspicion, 0 when none is open.
func (s *Store) FollowSuspicion(ctx context.Context, x Suspicion) (int64, error) {
	open, err := s.OpenSuspicions(ctx)
	if err != nil {
		return 0, err
	}
	for _, o := range open {
		if o.User != x.User || o.Address != x.Address {
			continue
		}
		if x.Session == "" {
			return o.ID, nil
		}
		_, err := s.db.ExecContext(ctx, "UPDATE suspicion SET session = ?, session_start = ? WHERE id = ?", x.Session, x.SessionStart.UnixMicro(), o.ID)
		return o.ID, err
	}
	return 0, nil
}

// KeepCountermeasure keeps c by its suspicion, action and arguments. One that is kept already only takes a proposal over.
func (s *Store) KeepCountermeasure(ctx context.Context, c Countermeasure) error {
	raw, err := json.Marshal(c.Args)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO countermeasure (suspicion, action, args, proposal) VALUES (?, ?, ?, ?)
		ON CONFLICT (suspicion, action, args) DO UPDATE SET proposal = excluded.proposal WHERE excluded.proposal != ''`,
		c.Suspicion, c.Action, string(raw), c.Proposal)
	return err
}

// Countermeasures returns those of the open suspicions, the oldest first.
func (s *Store) Countermeasures(ctx context.Context) ([]Countermeasure, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, suspicion, action, args, proposal FROM countermeasure
		WHERE suspicion IN (SELECT id FROM suspicion WHERE cleared_at IS NULL) ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Countermeasure
	for rows.Next() {
		var c Countermeasure
		var args string
		if err := rows.Scan(&c.ID, &c.Suspicion, &c.Action, &args, &c.Proposal); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(args), &c.Args); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DropCountermeasure forgets the countermeasure id.
func (s *Store) DropCountermeasure(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM countermeasure WHERE id = ?", id)
	return err
}

// NewKey is an SSH key that the watch saw for the first time.
type NewKey struct{ User, Fingerprint string }

// NewKeysSince returns the SSH keys that were found new at or after from, each once, the oldest first and at most limit.
func (s *Store) NewKeysSince(ctx context.Context, from time.Time, limit int) ([]NewKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user, detail FROM anomaly WHERE kind = ? AND ts >= ?
		GROUP BY user, detail ORDER BY MIN(id) LIMIT ?`, KindSSHKeyAdded, from.Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NewKey
	for rows.Next() {
		var k NewKey
		if err := rows.Scan(&k.User, &k.Fingerprint); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
