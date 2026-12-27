package securitystore

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const (
	// FailureRetention is how long a failed login is kept. It covers the day a suspicion looks back, with an hour
	// to spare for a look that is late.
	FailureRetention = 25 * time.Hour
	// MaxFailuresPerAddress and MaxFailures bound the failed logins kept against a flood; the newest stay.
	MaxFailuresPerAddress = 100
	MaxFailures           = 100_000
)

// KindBreakInSuspicion is the event of a suspicion. It is kept in its own table, not in the history of the anomalies.
const KindBreakInSuspicion = "break-in-suspicion"

// Suspicion is a successful login that followed many failed ones or a ban of its address. It stays open until an
// administrator clears it with a reason.
type Suspicion struct {
	ID      int64
	Time    time.Time
	User    string
	Address string
	// Failures is the number of failed logins of the address in the day before, at most MaxFailuresPerAddress.
	Failures int
	// BannedBy lists the blocking tools that banned the address in that day, empty without a ban.
	BannedBy string
	// Session is the ID of the session of systemd-logind that the login opened and SessionStart its beginning, both empty
	// where they are not known.
	Session      string
	SessionStart time.Time
}

// Reason says in words why the login is suspicious.
func (s Suspicion) Reason() string {
	var parts []string
	if s.Failures > 0 {
		n := strconv.Itoa(s.Failures)
		if s.Failures >= MaxFailuresPerAddress {
			n = "at least " + n
		}
		word := " failed logins"
		if s.Failures == 1 {
			word = " failed login"
		}
		parts = append(parts, n+word)
	}
	if s.BannedBy != "" {
		parts = append(parts, "a ban by "+s.BannedBy)
	}
	return strings.Join(parts, " and ") + " in the 24 hours before"
}

// AddFailure records a failed login; seq tells the events of one second apart, so a repeated read adds nothing.
func (s *Store) AddFailure(ctx context.Context, address string, at time.Time, seq int64) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO login_failure (ts, seq, address) VALUES (?, ?, ?)", at.Unix(), seq, address)
	return err
}

// Failures counts the failed logins of the address from from to to, both included.
func (s *Store) Failures(ctx context.Context, address string, from, to time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM login_failure WHERE address = ? AND ts >= ? AND ts <= ?",
		address, from.Unix(), to.Unix()).Scan(&n)
	return n, err
}

// TrimFailures drops the oldest failed logins beyond the limits.
func (s *Store) TrimFailures(ctx context.Context) error {
	for _, q := range []string{
		fmt.Sprintf(`DELETE FROM login_failure WHERE (ts, seq) IN (SELECT ts, seq FROM
			(SELECT ts, seq, ROW_NUMBER() OVER (PARTITION BY address ORDER BY ts DESC, seq DESC) AS n FROM login_failure) WHERE n > %d)`, MaxFailuresPerAddress),
		fmt.Sprintf("DELETE FROM login_failure WHERE (ts, seq) IN (SELECT ts, seq FROM login_failure ORDER BY ts DESC, seq DESC LIMIT -1 OFFSET %d)", MaxFailures),
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// pruneFailures drops the failed logins older than FailureRetention. While the read of the logins is behind, the
// age counts from where it stands, so a login still to be read finds the failures before it.
func (s *Store) pruneFailures(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM login_failure WHERE ts < MIN(?, COALESCE((SELECT value FROM meta WHERE key = 'auth.sec'), ?)) - ?",
		now.Unix(), now.Unix(), int64(FailureRetention/time.Second))
	return err
}

// BannedBy returns the tools that banned the address at some time from from to to, joined by " and ". A ban of an
// address range counts for the addresses in it.
func (s *Store) BannedBy(ctx context.Context, address string, from, to time.Time) (string, error) {
	addr, err := netip.ParseAddr(address)
	if err != nil {
		return "", nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT tool, address FROM ban WHERE first_seen <= ? AND (gone_at IS NULL OR gone_at >= ?) ORDER BY tool", to.Unix(), from.Unix())
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var tools []string
	for rows.Next() {
		var tool, banned string
		if err := rows.Scan(&tool, &banned); err != nil {
			return "", err
		}
		if (len(tools) == 0 || tools[len(tools)-1] != tool) && covers(banned, addr) {
			tools = append(tools, tool)
		}
	}
	return strings.Join(tools, " and "), rows.Err()
}

func covers(banned string, addr netip.Addr) bool {
	if a, err := netip.ParseAddr(banned); err == nil {
		return a.Unmap() == addr.Unmap()
	}
	p, err := netip.ParsePrefix(banned)
	return err == nil && p.Contains(addr.Unmap())
}

// AddSuspicion opens a suspicion; added is false when one of the account and address is open already.
func (s *Store) AddSuspicion(ctx context.Context, x Suspicion) (added bool, err error) {
	var start int64
	if !x.SessionStart.IsZero() {
		start = x.SessionStart.UnixMicro()
	}
	res, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO suspicion (ts, user, address, failures, banned_by, session, session_start) VALUES (?, ?, ?, ?, ?, ?, ?)",
		x.Time.Unix(), x.User, x.Address, x.Failures, x.BannedBy, x.Session, start)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// OpenSuspicions returns the suspicions nobody cleared, newest first. An empty result means there is no open
// suspicion of a break-in.
func (s *Store) OpenSuspicions(ctx context.Context) ([]Suspicion, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, ts, user, address, failures, banned_by, session, session_start FROM suspicion WHERE cleared_at IS NULL ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Suspicion{}
	for rows.Next() {
		var x Suspicion
		var ts, start int64
		if err := rows.Scan(&x.ID, &ts, &x.User, &x.Address, &x.Failures, &x.BannedBy, &x.Session, &start); err != nil {
			return nil, err
		}
		x.Time = time.Unix(ts, 0).UTC()
		if start != 0 {
			x.SessionStart = time.UnixMicro(start).UTC()
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ErrNoSuspicion is the answer for an ID without an open suspicion.
var ErrNoSuspicion = errors.New("no open suspicion with this ID")

// ClearSuspicion closes the open suspicion id with the reason of the administrator. The caller checks the reason
// and that the person may clear it.
func (s *Store) ClearSuspicion(ctx context.Context, id int64, reason string, at time.Time) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("a suspicion is cleared with a reason only")
	}
	res, err := s.db.ExecContext(ctx, "UPDATE suspicion SET cleared_at = ?, cleared_reason = ? WHERE id = ? AND cleared_at IS NULL",
		at.Unix(), reason, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNoSuspicion
	}
	return err
}
