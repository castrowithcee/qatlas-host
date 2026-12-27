package breakinrun

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// login is the login of a suspicion as the journal of the system has it.
type login struct {
	roothelper.AuthEvent
	addr netip.Addr
}

// key names the login for good: the journal stamps every line in microseconds.
func (l login) key() string {
	return strconv.FormatInt(l.Time.UnixMicro(), 10) + " " + l.addr.String() + " " + l.User
}

// addressOf takes the order apart and refuses what no suspicion of the watch looks like.
func (o Order) addressOf() (netip.Addr, error) {
	addr, err := netip.ParseAddr(o.Address)
	if err != nil || addr.Zone() != "" || addr.Unmap().String() != o.Address || o.User == "" || o.Time <= 0 {
		return netip.Addr{}, &Error{CodeInvalid}
	}
	return addr, nil
}

// prove finds the login of the order in the journal of the system and shows that it is a suspicion, by the rule of the
// watch: enough failed logins of its address in the day before, or a ban.
func (r *Runner) prove(ctx context.Context, o Order, addr netip.Addr) (login, error) {
	from := o.Time - int64(breakin.Window/time.Second)
	failures := 0
	found, err := r.Logins(ctx, time.Unix(from, 0), func(e roothelper.AuthEvent) bool {
		at := e.Time.Unix()
		if key, ok := breakin.OriginKey(e.From); !ok || key != o.Address || at < from || at > o.Time {
			return false
		}
		if !e.Success {
			failures++
			return false
		}
		return at == o.Time && e.User == o.User
	})
	if err != nil {
		return login{}, fmt.Errorf("read the logins: %w", err)
	}
	if len(found) == 0 {
		return login{}, &Error{CodeNotConfirmed}
	}
	if !breakin.Suspicious(failures, false) {
		banned, err := r.Banned(ctx, addr, time.Unix(from, 0), time.Unix(o.Time, 0).Add(breakin.BanLag))
		if err != nil {
			r.logf("the bans of %s cannot be read in full: %v", addr, err)
		}
		if !breakin.Suspicious(failures, banned) {
			return login{}, &Error{CodeNotConfirmed}
		}
	}
	// Of two logins in one second the named one, else one whose session is there.
	at := slices.IndexFunc(found, func(e roothelper.AuthEvent) bool { return e.Session != "" && e.Session == o.Session })
	if at < 0 {
		at = max(slices.IndexFunc(found, func(e roothelper.AuthEvent) bool { return e.Session != "" }), 0)
	}
	return login{AuthEvent: found[at], addr: addr}, nil
}

// check says whether the address of a login at that second may be answered now. All of it can change while a run waits.
func (r *Runner) check(addr netip.Addr, at int64) (breakin.Setting, error) {
	set, err := r.Setting()
	if err != nil {
		return set, fmt.Errorf("read the setting: %w", err)
	}
	if !set.On {
		return set, &Error{CodeOff}
	}
	if age := r.Now().Unix() - at; age < 0 || age > int64(maxAge/time.Second) {
		return set, &Error{CodeTooOld}
	}
	own, err := r.Own()
	if err != nil {
		return set, fmt.Errorf("read the addresses of this host: %w", err)
	}
	if addr.IsLoopback() || slices.Contains(own, addr) {
		return set, &Error{CodeOwnAddress}
	}
	known, err := r.Known()
	if err != nil {
		return set, fmt.Errorf("read the known addresses: %w", err)
	}
	if slices.Contains(known, addr.String()) {
		return set, &Error{CodeKnown}
	}
	return set, nil
}
