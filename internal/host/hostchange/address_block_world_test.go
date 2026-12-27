package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// blockWorld is an invented host with fail2ban, CrowdSec or both. fail2ban behaves as 0.11 to 1.1 do: a ban by hand has no
// time of its own but that of the jail, only its database keeps the time it began with, and a jail that starts takes its
// bans from there.
type blockWorld struct {
	t     *testing.T
	root  string
	now   time.Time
	calls []string
	login *sessionWorld
	// installed and up are fail2ban, noNft a host without nft, noDB one whose fail2ban keeps no database.
	installed, up, noNft, noDB bool
	loaded                     bool
	jailTime                   int64
	memory, database           map[string]fakeBan
	// actionFails is a fail2ban whose action does not reach the firewall.
	actionFails bool

	crowdSec, bouncer bool
	nextID            int64
	decisions         []crowdsecDecision
}

// fakeBan begins at since and takes seconds, 0 for the time of the jail.
type fakeBan struct{ since, seconds int64 }

const blockJailTime = 90 * 24 * 3600

func newBlockWorld(t *testing.T) (*blockWorld, *Runner) {
	t.Helper()
	w := &blockWorld{t: t, root: t.TempDir(), now: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), login: newSessionWorld(t), installed: true, up: true,
		memory: map[string]fakeBan{}, database: map[string]fakeBan{}, nextID: 7}
	for _, p := range []string{blockActionPath, blockJailPath} {
		if err := os.MkdirAll(filepath.Dir(w.root+p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldRead, oldCscli := fail2banRead, cscli
	fail2banRead, cscli = w.read, w.cscli
	t.Cleanup(func() { fail2banRead, cscli = oldRead, oldCscli })
	reg := NewRegistry()
	h := AddressHost{Login: w.login.host(105), Root: w.root, Env: pkgmgr.Env{Run: w.nft, Now: func() time.Time { return w.now }},
		Own: func() ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("203.0.113.1"), netip.MustParseAddr("2001:db8:1::1")}, nil
		}}
	if err := RegisterAddressActions(reg, h); err != nil {
		t.Fatal(err)
	}
	if err := registerFail2banActions(reg); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	clock := w.now
	return w, &Runner{Registry: reg, Journal: j, Exec: w, SudoUID: 1000,
		Now:    func() time.Time { clock = clock.Add(time.Second); return clock },
		Record: func(AuditEntry) error { return nil }}
}

func (w *blockWorld) secondsOf(b fakeBan) int64 {
	if b.seconds == 0 {
		return w.jailTime
	}
	return b.seconds
}

func (w *blockWorld) read(_ context.Context, args ...string) (string, bool, error) {
	fail := errors.New("exit status 255")
	switch all := strings.Join(args, " "); {
	case !w.installed:
		return "", false, nil
	case !w.up:
		return "", true, fail
	case all == "ping":
		return "Server replied: pong\n", true, nil
	case all == "get dbfile" && w.noDB:
		return "Database currently disabled\n", true, nil
	case all == "get dbfile":
		return "Current database file is:\n`- /var/lib/fail2ban/fail2ban.sqlite3\n", true, nil
	case all == "get "+BlockJail+" banip --with-time" && w.loaded:
		var b strings.Builder
		for addr, ban := range w.memory {
			n := w.secondsOf(ban)
			fmt.Fprintf(&b, "%s \t%s + %d = %s\n", addr, time.Unix(ban.since, 0).Format(fail2banTime), n, time.Unix(ban.since+n, 0).Format(fail2banTime))
		}
		return b.String() + "\n", true, nil
	}
	return "", true, fail
}

func (w *blockWorld) nft(_ context.Context, name string, args ...string) ([]byte, error) {
	if w.noNft {
		return nil, exec.ErrNotFound
	}
	if name == "nft" && args[0] == "get" {
		addr := strings.Trim(args[len(args)-1], "{ }")
		if _, ok := w.memory[addr]; !ok || w.actionFails || (args[4] == "addr6") != strings.Contains(addr, ":") {
			return nil, errors.New("nft: exit status 1")
		}
	}
	return nil, nil
}

func (w *blockWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	switch {
	case c.Builtin:
		return nil, runFileStep(c, systemFileOps)
	case c.Argv[0] == "cscli":
		return nil, w.decide(c.Argv[2:])
	case !w.up:
		return nil, errors.New("exit status 255")
	}
	return nil, w.fail2ban(c.Argv[1:])
}

func (w *blockWorld) fail2ban(args []string) error {
	if args[0] == "reload" {
		if !slices.Equal(args[1:], []string{"--restart", "--if-exists", BlockJail}) {
			return errors.New("another jail is touched")
		}
		for _, p := range []string{blockActionPath, blockJailPath} {
			if _, err := os.Stat(w.root + p); err != nil {
				return errors.New("no such jail or action")
			}
		}
		w.loaded, w.jailTime, w.memory = true, blockJailTime, map[string]fakeBan{}
		for addr, b := range w.database {
			if b.since+b.seconds > w.now.Unix() {
				w.memory[addr] = b
			}
		}
		return nil
	}
	if !w.loaded {
		return errors.New("the jail does not exist")
	}
	switch args[0] {
	case "stop":
		w.loaded, w.memory = false, map[string]fakeBan{}
		return nil
	case "set":
		switch args[2] {
		case "bantime":
			w.jailTime, _ = strconv.ParseInt(args[3], 10, 64)
			return nil
		case "unbanip":
			delete(w.memory, args[3])
			delete(w.database, args[3])
			return nil
		case "banip":
			if _, there := w.memory[args[3]]; !there {
				w.memory[args[3]] = fakeBan{since: w.now.Unix()}
				w.database[args[3]] = fakeBan{since: w.now.Unix(), seconds: w.jailTime}
			}
			return nil
		}
	}
	return errors.New("unexpected fail2ban-client " + strings.Join(args, " "))
}

func (w *blockWorld) cscli(_ context.Context, args ...string) ([]byte, []byte, error) {
	if !w.crowdSec {
		return nil, nil, &exec.Error{Name: "cscli", Err: exec.ErrNotFound}
	}
	if args[0] == "bouncers" {
		pulled := w.now.Add(-10 * time.Second)
		if !w.bouncer {
			pulled = time.Time{}
		}
		out, err := json.Marshal([]map[string]any{{"name": "qhost-reader", "type": "Go-http-client", "ip_address": "127.0.0.1", "last_pull": w.now},
			{"name": "another host", "type": "crowdsec-firewall-bouncer", "ip_address": "192.0.2.200", "last_pull": w.now},
			{"name": "fw", "type": "crowdsec-firewall-bouncer", "ip_address": "127.0.0.1", "last_pull": pulled}})
		return out, nil, err
	}
	// cscli lists only the longest decision of an address.
	var longest []crowdsecDecision
	for _, d := range w.decisions {
		if left, _ := time.ParseDuration(d.Duration); d.Value == args[3] {
			if had := time.Duration(0); len(longest) > 0 {
				had, _ = time.ParseDuration(longest[0].Duration)
				if left < had {
					continue
				}
			}
			longest = []crowdsecDecision{d}
		}
	}
	out, err := json.Marshal([]map[string]any{{"decisions": longest}, {"decisions": nil}})
	return out, nil, err
}

func (w *blockWorld) decide(args []string) error {
	switch args[0] {
	case "add":
		w.decisions = append(w.decisions, crowdsecDecision{ID: w.nextID, Duration: args[4], Scenario: args[8], Scope: "Ip", Type: "ban", Value: args[2]})
		w.nextID++
		return nil
	case "delete":
		n := len(w.decisions)
		w.decisions = slices.DeleteFunc(w.decisions, func(d crowdsecDecision) bool { return strconv.FormatInt(d.ID, 10) == args[2] })
		if len(w.decisions) < n {
			return nil
		}
	}
	return errors.New("exit status 1")
}

// blocks are the bans of the jail with the time each has in all, in fail2ban and in its database.
func (w *blockWorld) blocks() string {
	var out []string
	for _, addr := range slices.Sorted(maps.Keys(w.memory)) {
		out = append(out, fmt.Sprintf("%s %d/%d", addr, w.secondsOf(w.memory[addr]), w.database[addr].seconds))
	}
	return strings.Join(out, ", ")
}

// has bans an address before the test, as an earlier block of the host.
func (w *blockWorld) has(addr string, long, ago time.Duration) {
	w.t.Helper()
	for p, content := range map[string]string{blockActionPath: blockActionContent, blockJailPath: blockJailContent} {
		mkfile(w.t, w.root+p, content, 0o644)
	}
	b := fakeBan{since: w.now.Add(-ago).Unix(), seconds: int64(long / time.Second)}
	w.loaded, w.jailTime = true, blockJailTime
	w.memory[addr], w.database[addr] = b, b
}

func addressCutHosts() map[string]func(t *testing.T) cutHost {
	cut := func(before func(w *blockWorld)) func(t *testing.T) cutHost {
		return func(t *testing.T) cutHost {
			w, r := newBlockWorld(t)
			if before != nil {
				before(w)
			}
			h := voluntary(r, w.root, ActionAddressBlock, "", "198.51.100.66", "2h")
			h.state = func(t *testing.T) string {
				return files(t, w.root) + fmt.Sprintln(w.loaded, w.blocks())
			}
			return h
		}
	}
	return map[string]func(t *testing.T) cutHost{
		"address.block":                    cut(nil),
		"address.block, jail there":        cut(func(w *blockWorld) { w.has("192.0.2.40", 3*time.Hour, 0) }),
		"address.block, shorter one there": cut(func(w *blockWorld) { w.has("198.51.100.66", time.Hour, 0) }),
		"address.block, older jail there": cut(func(w *blockWorld) {
			w.has("192.0.2.40", 3*time.Hour, 3*time.Hour)
			delete(w.memory, "192.0.2.40")
			mkfile(w.t, w.root+blockJailPath, "[qhost-block]\nenabled = true\n", 0o644)
		}),
	}
}
