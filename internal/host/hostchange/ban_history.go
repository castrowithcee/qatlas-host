package hostchange

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"time"

	_ "github.com/castrowithcee/qatlas-kit/sqlite" // the driver
)

// BannedBetween reports whether fail2ban or CrowdSec banned the address at some time from from to to, as root reads it from
// the tools themselves. A ban that is over counts too: fail2ban keeps the bans of the last day in its database, and
// CrowdSec keeps the decisions of its alerts. A tool that is not installed bans nothing; the error is that of a tool that
// cannot be read, and the answer of the other one still counts.
func BannedBetween(ctx context.Context, addr netip.Addr, from, to time.Time) (bool, error) {
	banned, f2bErr := fail2banBannedBetween(ctx, addr, from, to)
	if banned {
		return true, nil
	}
	banned, csErr := crowdsecBannedBetween(ctx, addr, from, to)
	if banned {
		return true, nil
	}
	return false, errors.Join(f2bErr, csErr)
}

func fail2banBannedBetween(ctx context.Context, addr netip.Addr, from, to time.Time) (bool, error) {
	out, found, err := fail2banRead(ctx, "get", "dbfile")
	if !found {
		return false, nil
	}
	i := strings.Index(out, "/")
	if err != nil || i < 0 {
		return false, errors.New("fail2ban does not run or keeps no database, so its earlier bans cannot be read")
	}
	path, _, _ := strings.Cut(out[i:], "\n")
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: strings.TrimSpace(path)}).EscapedPath()+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	// A ban without an end has a negative time.
	rows, err := db.QueryContext(ctx, "SELECT DISTINCT ip FROM bans WHERE ip IS NOT NULL AND timeofban <= ? AND (bantime < 0 OR timeofban + bantime >= ?)", to.Unix(), from.Unix())
	if err != nil {
		return false, fmt.Errorf("read the bans of fail2ban: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var ip string
		if err := rows.Scan(&ip); err != nil {
			return false, err
		}
		if coversAddr(ip, addr) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// coversAddr reports whether banned, an address or a range, holds the address.
func coversAddr(banned string, addr netip.Addr) bool {
	if a, err := netip.ParseAddr(banned); err == nil {
		return a.Unmap() == addr.Unmap()
	}
	p, err := netip.ParsePrefix(banned)
	return err == nil && p.Contains(addr.Unmap())
}

// banOrigins are the decisions of CrowdSec that count: those it made from the logs of this host and those made by hand.
// The shared lists name thousands of addresses that never did anything here.
var banOrigins = []string{"crowdsec", "cscli"}

func crowdsecBannedBetween(ctx context.Context, addr netip.Addr, from, to time.Time) (bool, error) {
	argv := []string{"cscli", "alerts", "list", "--ip", addr.String(), "-o", "json"}
	out, errOut, err := cscli(ctx, argv[1:]...)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return false, nil
	case err != nil:
		return false, cscliFailure(argv, errOut, err, nil)
	}
	var alerts []struct {
		CreatedAt time.Time `json:"created_at"`
		Decisions []struct {
			crowdsecDecision
			Origin string `json:"origin"`
		} `json:"decisions"`
	}
	if json.Unmarshal(out, &alerts) != nil {
		return false, fmt.Errorf("the output of '%s' is not the expected JSON", strings.Join(argv, " "))
	}
	now := time.Now()
	for _, a := range alerts {
		for _, d := range a.Decisions {
			// The time left is negative once the ban is over.
			left, err := time.ParseDuration(d.Duration)
			if err == nil && d.Type == "ban" && slices.Contains(banOrigins, d.Origin) && coversAddr(d.Value, addr) &&
				!a.CreatedAt.After(to) && !now.Add(left).Before(from) {
				return true, nil
			}
		}
	}
	return false, nil
}
