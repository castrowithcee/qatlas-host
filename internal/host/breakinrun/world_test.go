package breakinrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

const (
	attacker = "198.51.100.66"
	hostAddr = "203.0.113.1"
)

// world is an invented host with its journal of logins and a registry whose two actions only note their arguments.
type world struct {
	t                    *testing.T
	runner               *Runner
	setting              breakin.Setting
	known                []string
	knownErr, settingErr error
	banned               bool

	mu     sync.Mutex
	now    time.Time
	logins []roothelper.AuthEvent
	ran    []string
	// refuse and broken are the errors of an action before and while it runs, by its ID.
	refuse, broken map[string]error
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, setting: breakin.Setting{On: true, BlockTime: time.Hour}, now: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
		refuse: map[string]error{}, broken: map[string]error{}}
	registry := hostchange.NewRegistry()
	for _, id := range []string{hostchange.ActionAddressBlock, hostchange.ActionSessionEnd} {
		if err := registry.Register(hostchange.Definition{ID: id, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: append([]string{id}, args...)}},
				Capture: func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), w.refuse[id] }}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(t.TempDir(), "host")
	w.runner = &Runner{
		Setting: func() (breakin.Setting, error) { return w.setting, w.settingErr },
		Known:   func() ([]string, error) { return w.known, w.knownErr },
		Own:     func() ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr(hostAddr)}, nil },
		Logins:  w.read,
		Banned: func(_ context.Context, addr netip.Addr, from, to time.Time) (bool, error) {
			if addr.String() != attacker || to.Sub(from) != breakin.Window+breakin.BanLag {
				t.Errorf("bans of %s from %s to %s", addr, from, to)
			}
			return w.banned, nil
		},
		Runs: Runs{Dir: filepath.Join(dir, "break-in-reactions"), Owner: uint32(os.Getuid())},
		Journal: func() (*hostchange.Journal, error) {
			return hostchange.OpenJournal(filepath.Join(dir, "journal"), os.Getuid())
		},
		Changes: func(j *hostchange.Journal) *hostchange.Runner {
			return &hostchange.Runner{Registry: registry, Journal: j, Exec: w, Now: w.clock, Automatic: true}
		},
		Now: w.clock, Log: testLog{t}, Allowed: []uint32{uint32(os.Getuid())}, LockWait: 5 * time.Second,
	}
	return w
}

type testLog struct{ t *testing.T }

func (l testLog) Write(p []byte) (int, error) {
	l.t.Log(strings.TrimSpace(string(p)))
	return len(p), nil
}

func (w *world) clock() time.Time { w.mu.Lock(); defer w.mu.Unlock(); return w.now }

func (w *world) Run(_ context.Context, c hostchange.Command) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ran = append(w.ran, strings.Join(c.Argv, " "))
	return nil, w.broken[c.Argv[0]]
}

func (w *world) read(_ context.Context, since time.Time, keep func(roothelper.AuthEvent) bool) (out []roothelper.AuthEvent, err error) {
	for _, e := range w.logins {
		if !e.Time.Before(since) && keep(e) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (w *world) login(ago time.Duration, user, from string, ok bool, session string) roothelper.AuthEvent {
	e := roothelper.AuthEvent{Time: w.now.Add(-ago).Add(123 * time.Microsecond), User: user, From: from, Success: ok}
	if session != "" {
		e.Session, e.SessionStart = session, e.Time.Add(time.Second)
	}
	w.logins = append(w.logins, e)
	return e
}

// breakIn is a login a minute ago after ten failed ones and the order the watch makes of it.
func (w *world) breakIn(user, from, session string) Order {
	for i := range breakin.MinFailures {
		w.login(time.Hour+time.Duration(i)*time.Minute, user, from, false, "")
	}
	e := w.login(time.Minute, user, from, true, session)
	return Order{User: user, Address: from, Time: e.Time.Unix(), Session: session}
}

// want runs the order and checks the code of its refusal, empty for none, and what ran.
func (w *world) want(o Order, code string, ran ...string) Outcome {
	w.t.Helper()
	w.ran = nil
	resp := w.runner.answer(context.Background(), o)
	if resp.Error != code {
		w.t.Fatalf("answer %q, want %q", resp.Error, code)
	}
	if got := strings.Join(w.ran, "|"); got != strings.Join(ran, "|") {
		w.t.Fatalf("ran %q, want %q", got, ran)
	}
	if resp.Outcome == nil {
		return Outcome{}
	}
	return *resp.Outcome
}

func (w *world) entries() []hostchange.Entry {
	w.t.Helper()
	j, err := w.runner.Journal()
	if err != nil {
		w.t.Fatal(err)
	}
	list, err := j.List()
	if err != nil {
		w.t.Fatal(err)
	}
	return list
}

func (w *world) ask(raw string) (response, error) {
	path := filepath.Join(w.t.TempDir(), "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		w.t.Fatal(err)
	}
	defer l.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := l.Accept()
		if err == nil {
			err = w.runner.ServeConn(context.Background(), conn.(*net.UnixConn))
			_ = conn.Close()
		}
		done <- err
	}()
	if raw == "" {
		_, err = Client{Socket: path}.React(context.Background(), Order{User: "demo", Address: attacker, Time: 1})
		return response{}, errors.Join(err, <-done)
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		w.t.Fatal(err)
	}
	defer conn.Close()
	_, _ = fmt.Fprint(conn, raw)
	_ = conn.(*net.UnixConn).CloseWrite()
	var resp response
	err = json.NewDecoder(conn).Decode(&resp)
	return resp, errors.Join(err, <-done)
}

func noBans(context.Context, netip.Addr, time.Time, time.Time) (bool, error) { return false, nil }
