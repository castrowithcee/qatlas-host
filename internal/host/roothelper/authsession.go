package roothelper

import (
	"context"
	"net/netip"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
)

// The sshd process that writes the "Accepted" line of a login also opens its PAM session and so leads the session of
// logind: sshd [priv] before OpenSSH 9.8 and sshd-session [priv] since then, for root without the second process too. It
// opens the session right after the line.
const (
	// sessionAfter is how long after the line the session may begin, for a slow PAM module.
	sessionAfter = time.Minute
	// sessionBefore allows for journald that stamps a line late.
	sessionBefore = 5 * time.Second
)

// addSessions gives each successful login its session, pids holding the process of each event. A login without exactly
// one session that fits in every point stays without one.
func (h *Helper) addSessions(ctx context.Context, events []AuthEvent, pids []int) {
	if h.Sessions == nil {
		return
	}
	var sessions []loginsession.Session
	read := false
	for i := range events {
		if !events[i].Success || pids[i] <= 1 {
			continue
		}
		if !read {
			var err error
			if sessions, err = h.Sessions(ctx); err != nil {
				h.logf("the logins stay without their sessions: %v", err)
				return
			}
			read = true
		}
		if s, ok := sessionOf(events[i], pids[i], sessions); ok {
			events[i].Session, events[i].SessionStart = s.ID, s.Start
		}
	}
}

func sessionOf(ev AuthEvent, pid int, sessions []loginsession.Session) (found loginsession.Session, ok bool) {
	for _, s := range sessions {
		if !s.Login() || s.Leader != pid || s.User != ev.User || s.Start.Before(ev.Time.Add(-sessionBefore)) || s.Start.After(ev.Time.Add(sessionAfter)) ||
			otherAddress(s.RemoteHost, ev.From) {
			continue
		}
		if ok {
			return loginsession.Session{}, false
		}
		found, ok = s, true
	}
	return found, ok
}

// otherAddress reports whether both are addresses and differ. The session may name its host instead.
func otherAddress(a, b string) bool {
	x, errX := netip.ParseAddr(a)
	y, errY := netip.ParseAddr(b)
	return errX == nil && errY == nil && x.Unmap() != y.Unmap()
}
