package hostchange

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/netip"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// banWorld is a host whose fail2ban keeps the database at path, and whose CrowdSec answers alerts.
func banWorld(t *testing.T, path string, alerts any) {
	t.Helper()
	oldRead, oldCscli := fail2banRead, cscli
	t.Cleanup(func() { fail2banRead, cscli = oldRead, oldCscli })
	fail2banRead = func(context.Context, ...string) (string, bool, error) {
		return "Current database file is:\n`- " + path + "\n", path != "", nil
	}
	cscli = func(_ context.Context, args ...string) ([]byte, []byte, error) {
		if alerts == nil {
			return nil, nil, &exec.Error{Name: "cscli", Err: exec.ErrNotFound}
		}
		if args[0] != "alerts" || args[2] != "--ip" || args[3] != "198.51.100.66" {
			return nil, nil, errors.New("unexpected cscli call")
		}
		out, err := json.Marshal(alerts)
		return out, nil, err
	}
}

func bannedAt(t *testing.T, login time.Time) bool {
	t.Helper()
	banned, err := BannedBetween(t.Context(), netip.MustParseAddr("198.51.100.66"), login.Add(-24*time.Hour), login)
	if err != nil {
		t.Fatal(err)
	}
	return banned
}

func TestAnEarlierBanOfFail2banCounts(t *testing.T) {
	login := time.Unix(1893553445, 0)
	for name, c := range map[string]struct {
		ip     string
		ago    time.Duration
		length int64
		want   bool
	}{
		"over since hours":      {"198.51.100.66", 5 * time.Hour, 600, true},
		"without an end":        {"198.51.100.66", 48 * time.Hour, -1, true},
		"a range":               {"198.51.100.0/24", time.Hour, 600, true},
		"over the day before":   {"198.51.100.66", 48 * time.Hour, 600, false},
		"after the login":       {"198.51.100.66", -time.Hour, 600, false},
		"of another address":    {"198.51.100.67", time.Hour, 600, false},
		"a name and no address": {"example.org", time.Hour, 600, false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "fail2ban.sqlite3")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			// The table of fail2ban 0.11 to 1.1.
			if _, err := db.Exec("CREATE TABLE bans(jail TEXT NOT NULL, ip TEXT, timeofban INTEGER NOT NULL, bantime INTEGER NOT NULL, bancount INTEGER NOT NULL default 1, data JSON)"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO bans (jail, ip, timeofban, bantime) VALUES ('sshd', ?, ?, ?)", c.ip, login.Add(-c.ago).Unix(), c.length); err != nil {
				t.Fatal(err)
			}
			banWorld(t, path, nil)
			if got := bannedAt(t, login); got != c.want {
				t.Errorf("banned %v", got)
			}
		})
	}
}

func TestAnEarlierDecisionOfCrowdSecCounts(t *testing.T) {
	login := time.Now().Add(-time.Minute)
	alert := func(created time.Duration, origin, kind, value, left string) any {
		return []map[string]any{{"created_at": login.Add(-created), "decisions": []map[string]any{
			{"origin": origin, "type": kind, "scope": "Ip", "value": value, "duration": left}}}}
	}
	for name, c := range map[string]struct {
		alerts any
		want   bool
	}{
		"over":               {alert(5*time.Hour, "crowdsec", "ban", "198.51.100.66", "-1h2m3.5s"), true},
		"by hand":            {alert(5*time.Hour, "cscli", "ban", "198.51.100.66", "3h"), true},
		"a range":            {alert(5*time.Hour, "crowdsec", "ban", "198.51.100.0/24", "3h"), true},
		"a shared list":      {alert(5*time.Hour, "CAPI", "ban", "198.51.100.66", "3h"), false},
		"no ban":             {alert(5*time.Hour, "crowdsec", "captcha", "198.51.100.66", "3h"), false},
		"over long ago":      {alert(72*time.Hour, "crowdsec", "ban", "198.51.100.66", "-48h"), false},
		"after the login":    {alert(-30*time.Second, "crowdsec", "ban", "198.51.100.66", "4h"), false},
		"no alert":           {json.RawMessage("null"), false},
		"no installed tools": {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			banWorld(t, "", c.alerts)
			if got := bannedAt(t, login); got != c.want {
				t.Errorf("banned %v", got)
			}
		})
	}
}

// One tool that cannot be read does not hide what the other one says.
func TestAToolThatCannotBeReadIsAnErrorOnlyWithoutABan(t *testing.T) {
	banWorld(t, filepath.Join(t.TempDir(), "none.sqlite3"), []map[string]any{{"created_at": time.Now().Add(-time.Hour), "decisions": []map[string]any{
		{"origin": "crowdsec", "type": "ban", "scope": "Ip", "value": "198.51.100.66", "duration": "3h"}}}})
	if !bannedAt(t, time.Now()) {
		t.Error("the ban of CrowdSec is lost")
	}
	banWorld(t, filepath.Join(t.TempDir(), "none.sqlite3"), nil)
	if _, err := BannedBetween(t.Context(), netip.MustParseAddr("198.51.100.66"), time.Now().Add(-time.Hour), time.Now()); err == nil {
		t.Error("no error")
	}
}
