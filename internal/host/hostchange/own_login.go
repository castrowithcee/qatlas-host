package hostchange

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
)

// What the person behind a change must not cut off: the login the change runs in and the address it came from. Where that
// login cannot be told for certain, as in tmux, whose server outlives the login that started it, every session of the
// person counts as their own.

// LoginHost is what finds the login of the caller. Tests replace it.
type LoginHost struct {
	// Proc is the proc tree and PID the process whose login counts.
	Proc string
	PID  int
	// Sessions lists the sessions of systemd-logind.
	Sessions func(ctx context.Context) ([]loginsession.Session, error)
	// Nobody says that no person is behind the change, because a unit of the system runs it by itself. Then no login is an
	// own one; otherwise every login could be.
	Nobody bool
}

// DefaultLoginHost finds the login of this process.
func DefaultLoginHost() LoginHost {
	return LoginHost{Proc: "/proc", PID: os.Getpid(), Sessions: func(ctx context.Context) ([]loginsession.Session, error) {
		return loginsession.List(ctx, loginsession.System)
	}}
}

// ownLogin is what counts as the own login of the person behind a change.
type ownLogin struct {
	// sessions are the own sessions: the one the change runs in when certain, otherwise every one that can be it.
	sessions []loginsession.Session
	certain  bool
	// addrs are the addresses they came from.
	addrs []netip.Addr
	// unknown is a session among them that does not tell its address; empty when every one does.
	unknown string
}

func (o ownLogin) has(id string) bool {
	return slices.ContainsFunc(o.sessions, func(s loginsession.Session) bool { return s.ID == id })
}

// own finds the own login among the sessions.
func (h LoginHost) own(ctx context.Context, sessions []loginsession.Session) ownLogin {
	if h.Nobody {
		return ownLogin{}
	}
	above := h.above()
	from, fromErr := LoginAddr(h.Proc, h.PID)
	// The process that opened the session of a login is above everything that runs in the login. A session that is closing
	// has lost that process, and another one may have its PID by now.
	for _, s := range sessions {
		if s.Login() && !s.Closing() && slices.Contains(above, s.Leader) {
			o := ownLogin{sessions: []loginsession.Session{s}, certain: true}
			switch {
			case fromErr == nil:
				o.addrs = []netip.Addr{from}
			default:
				o.addFrom(s)
			}
			return o
		}
	}
	var o ownLogin
	uids := h.personUIDs(ctx)
	for _, s := range sessions {
		if s.Login() && (len(uids) == 0 || slices.Contains(uids, s.UID)) {
			o.sessions = append(o.sessions, s)
			o.addFrom(s)
		}
	}
	// A program that goes on without its login, such as the server of tmux or mosh, still tells where that came from.
	for _, pid := range above {
		if a, ok := h.clientAddr(pid); ok {
			o.addrs = append(o.addrs, a)
		}
	}
	return o
}

func (o *ownLogin) addFrom(s loginsession.Session) {
	a, err := netip.ParseAddr(s.RemoteHost)
	switch {
	case err == nil:
		o.addrs = append(o.addrs, a.WithZone("").Unmap())
	case s.Remote:
		o.unknown = s.ID
	}
}

// personUIDs are the users the person behind the change is known as: the one behind sudo and the one who logged in, which
// the kernel keeps through sudo, su and tmux. Nobody means the person is unknown.
func (h LoginHost) personUIDs(ctx context.Context) []int {
	var uids []int
	if uid := ActingUID(ctx); uid > 0 {
		uids = append(uids, uid)
	}
	data, err := os.ReadFile(filepath.Join(h.Proc, strconv.Itoa(h.PID), "loginuid"))
	if uid, perr := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 32); err == nil && perr == nil && uid != 1<<32-1 {
		uids = append(uids, int(uid))
	}
	return uids
}

// above are the process of the change and every process above it, up to the first of the host.
func (h LoginHost) above() []int {
	var pids []int
	for pid := h.PID; pid > 1 && len(pids) < maxLoginDepth; {
		pids = append(pids, pid)
		ppid, _, err := processStart(h.Proc, pid)
		if err != nil {
			break
		}
		pid = ppid
	}
	return pids
}

func (h LoginHost) clientAddr(pid int) (netip.Addr, bool) {
	env, err := os.ReadFile(filepath.Join(h.Proc, strconv.Itoa(pid), "environ"))
	if err != nil {
		return netip.Addr{}, false
	}
	f, err := connectionOf(env)
	if err != nil {
		return netip.Addr{}, false
	}
	a, err := netip.ParseAddr(f[0])
	return a.WithZone("").Unmap(), err == nil
}

// refuseOwnAddress refuses a block of the address when the own login of the person came from it or may have.
func (h LoginHost) refuseOwnAddress(ctx context.Context, addr netip.Addr) error {
	if h.Nobody {
		return nil
	}
	sessions, err := h.Sessions(ctx)
	if err != nil {
		// Without logind only a login over SSH that this process runs in is certain.
		from, aerr := LoginAddr(h.Proc, h.PID)
		switch {
		case aerr != nil:
			return Refusef("qhost cannot tell where your own login came from, so it does not block an address that may be yours: %v", err)
		case from.WithZone("") == addr:
			return errOwnAddress(addr)
		}
		return nil
	}
	own := h.own(ctx, sessions)
	switch {
	case slices.Contains(own.addrs, addr) && own.certain:
		return errOwnAddress(addr)
	case slices.Contains(own.addrs, addr):
		return Refusef("%s is the address of one of your logins, and qhost cannot tell which one this command runs in. Blocking it can lock "+
			"you out"+wayCertainLogin, addr)
	case own.unknown != "":
		return Refusef("your session %s does not tell the address it came from, so qhost does not block an address that may be yours"+wayCertainLogin, own.unknown)
	}
	return nil
}

func errOwnAddress(addr netip.Addr) error {
	return Refusef("%s is the address your own login came from; blocking it would lock you out. If it is also the address of an attack, "+
		"log in from another address first", addr)
}

// refuseOwnSession refuses to end a session that the person is logged in with or may be.
func (h LoginHost) refuseOwnSession(ctx context.Context, id string, sessions []loginsession.Session) error {
	own := h.own(ctx, sessions)
	switch {
	case !own.has(id):
		return nil
	case own.certain:
		return Refusef("session %s is the one you are logged in with; log out to end it", id)
	}
	return Refusef("qhost cannot tell which session this command runs in, so session %s may be your own"+wayCertainLogin, id)
}

// connectionOf reads client address, client port, server address and server port from SSH_CONNECTION in an environment as
// the proc tree shows it.
func connectionOf(env []byte) ([]string, error) {
	for _, v := range strings.Split(string(env), "\x00") {
		if conn, ok := strings.CutPrefix(v, "SSH_CONNECTION="); ok {
			if f := strings.Fields(conn); len(f) == 4 {
				return f, nil
			}
		}
	}
	return nil, errors.New("the SSH login does not say where it came from")
}
