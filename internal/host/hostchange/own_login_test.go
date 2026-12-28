package hostchange

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
)

var sessionBegin = time.Date(2030, 1, 2, 3, 0, 0, 123456000, time.UTC)

// sessionWorld is an invented host with logins. The admin (UID 1000) is logged in from 192.0.2.10 with session 10, and an
// attacker with the same account from 198.51.100.66 with session 66. Process 105 is qhost behind sudo in session 10, and
// process 305 is qhost in a tmux whose server was started from an old login of 192.0.2.99.
type sessionWorld struct {
	*fakeProc
	sessions []loginsession.Session
	err      error
}

func adminSession(id string, leader int, from string) loginsession.Session {
	return loginsession.Session{ID: id, User: "demo-admin", UID: 1000, Start: sessionBegin, Leader: leader, Class: "user", State: "active", Remote: true, RemoteHost: from}
}

func newSessionWorld(t *testing.T) *sessionWorld {
	w := &sessionWorld{fakeProc: newFakeProc(t)}
	w.add(50, 1, 500, "sshd", "/usr/sbin/sshd")
	for _, l := range []struct {
		first int
		from  string
	}{{100, "192.0.2.10"}, {600, "198.51.100.66"}} {
		w.add(l.first, 50, 1000, "sshd-session", "/usr/lib/openssh/sshd-session")
		w.add(l.first+1, l.first, 1001, "sshd-session", "/usr/lib/openssh/sshd-session")
		w.add(l.first+2, l.first+1, 1002, "bash", "/usr/bin/bash")
		w.write(l.first+2, "environ", "SSH_CONNECTION="+l.from+" 50122 203.0.113.1 22\x00")
		w.add(l.first+3, l.first+2, 1003, "sudo", "/usr/bin/sudo")
		w.add(l.first+5, l.first+3, 1005, "qhost", "/usr/local/bin/qhost")
		w.write(l.first+5, "loginuid", "1000")
	}
	w.add(300, 1, 600, "tmux: server", "/usr/bin/tmux")
	w.write(300, "environ", "SSH_CONNECTION=192.0.2.99 50122 203.0.113.1 22\x00")
	w.add(302, 300, 700, "bash", "/usr/bin/bash")
	w.add(305, 302, 2005, "qhost", "/usr/local/bin/qhost")
	w.write(305, "loginuid", "1000")
	w.sessions = []loginsession.Session{adminSession("10", 100, "192.0.2.10"), adminSession("66", 600, "198.51.100.66"),
		{ID: "20", User: "demo-other", UID: 1001, Start: sessionBegin, Leader: 2000, Class: "user", State: "active", Remote: true, RemoteHost: "192.0.2.20"},
		{ID: "11", User: "demo-admin", UID: 1000, Start: sessionBegin, Leader: 1, Class: "manager", State: "active"}}
	return w
}

func (w *sessionWorld) write(pid int, name, content string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.root, strconv.Itoa(pid), name), []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *sessionWorld) host(pid int) LoginHost {
	return LoginHost{Proc: w.root, PID: pid, Sessions: func(context.Context) ([]loginsession.Session, error) { return w.sessions, w.err }}
}

func TestTheOwnLoginIsTheOneTheCommandRunsInOrElseEveryOneOfThePerson(t *testing.T) {
	const direct, tmux = 105, 305
	for name, c := range map[string]struct {
		pid, sudoUID int
		change       func(w *sessionWorld)
		own          []string // sessions that must not be ended
		free         []string // sessions that may
		addrs        []string // addresses that must not be blocked
		open         []string // addresses that may
	}{
		"right from a login": {direct, 1000, nil,
			[]string{"10"}, []string{"66", "20"}, []string{"192.0.2.10"}, []string{"198.51.100.66", "192.0.2.20"}},
		"as root after su": {direct, 0, nil,
			[]string{"10"}, []string{"66", "20"}, []string{"192.0.2.10"}, []string{"198.51.100.66"}},
		"in tmux": {tmux, 1000, nil,
			[]string{"10", "66"}, []string{"20"}, []string{"192.0.2.10", "198.51.100.66", "192.0.2.99"}, []string{"192.0.2.20"}},
		"in tmux as root, known by the login": {tmux, 0, nil,
			[]string{"10", "66"}, []string{"20"}, []string{"192.0.2.10", "192.0.2.99"}, []string{"192.0.2.20"}},
		"nobody knows who": {tmux, 0, func(w *sessionWorld) { w.write(tmux, "loginuid", "4294967295") },
			[]string{"10", "66", "20"}, nil, []string{"192.0.2.10", "192.0.2.20"}, []string{"192.0.2.30"}},
		"a closing session whose leader is another process now": {direct, 1000, func(w *sessionWorld) { w.sessions[0].State = "closing" },
			[]string{"10", "66"}, []string{"20"}, []string{"192.0.2.10"}, []string{"192.0.2.20"}},
		"mapped to IPv6": {tmux, 1000, func(w *sessionWorld) { w.sessions[0].RemoteHost = "::ffff:192.0.2.10" },
			[]string{"10"}, nil, []string{"192.0.2.10"}, []string{"192.0.2.20"}},
		"the host by its name, in tmux": {tmux, 1000, func(w *sessionWorld) { w.sessions[0].RemoteHost = "client.example" },
			[]string{"10"}, nil, []string{"192.0.2.10", "192.0.2.20"}, nil},
		"the host by its name, in the login": {direct, 1000, func(w *sessionWorld) { w.sessions[0].RemoteHost = "client.example" },
			[]string{"10"}, []string{"66"}, []string{"192.0.2.10"}, []string{"192.0.2.20"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newSessionWorld(t)
			if c.change != nil {
				c.change(w)
			}
			h, ctx := w.host(c.pid), withActor(t.Context(), c.sudoUID)
			for i, ids := range [][]string{c.own, c.free} {
				for _, id := range ids {
					if err := h.refuseOwnSession(ctx, id, w.sessions); (err != nil) != (i == 0) {
						t.Errorf("session %s: %v", id, err)
					}
				}
			}
			for i, addrs := range [][]string{c.addrs, c.open} {
				for _, a := range addrs {
					if err := h.refuseOwnAddress(ctx, netip.MustParseAddr(a)); (err != nil) != (i == 0) {
						t.Errorf("address %s: %v", a, err)
					}
				}
			}
		})
	}
}

func TestWithoutLogindOnlyALoginOverSSHIsCertain(t *testing.T) {
	w := newSessionWorld(t)
	w.err = errors.New("no bus")
	ctx := withActor(t.Context(), 1000)
	if err := w.host(105).refuseOwnAddress(ctx, netip.MustParseAddr("192.0.2.10")); err == nil {
		t.Error("the own address was not refused")
	}
	if err := w.host(105).refuseOwnAddress(ctx, netip.MustParseAddr("198.51.100.66")); err != nil {
		t.Error(err)
	}
	if err := w.host(305).refuseOwnAddress(ctx, netip.MustParseAddr("198.51.100.66")); err == nil {
		t.Error("nobody knows the own address, and one was not refused")
	}
}

// A unit that qhost runs by itself has no login of its own, so none of the logins there stops it.
func TestNobodyBehindAChangeOwnsNoLogin(t *testing.T) {
	w := newSessionWorld(t)
	h := w.host(1)
	addr := netip.MustParseAddr("198.51.100.66")
	if h.refuseOwnAddress(t.Context(), addr) == nil || h.refuseOwnSession(t.Context(), "66", w.sessions) == nil {
		t.Fatal("without a known person every login may be an own one")
	}
	h.Nobody = true
	if err := errors.Join(h.refuseOwnAddress(t.Context(), addr), h.refuseOwnSession(t.Context(), "66", w.sessions)); err != nil {
		t.Error(err)
	}
}
