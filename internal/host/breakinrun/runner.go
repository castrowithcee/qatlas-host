package breakinrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// Runner answers one order. Its fields are the only ways to the host, so tests replace them.
type Runner struct {
	// Setting reads the setting of the reaction, which only root writes.
	Setting func() (breakin.Setting, error)
	// Known reads the addresses known as harmless origins and Own those of this host.
	Known func() ([]string, error)
	Own   func() ([]netip.Addr, error)
	// Logins reads the logins since a time that keep takes from the journal of the system, each successful one with its
	// session.
	Logins func(ctx context.Context, since time.Time, keep func(roothelper.AuthEvent) bool) ([]roothelper.AuthEvent, error)
	// Banned says whether a blocking tool banned the address between two times.
	Banned func(ctx context.Context, addr netip.Addr, from, to time.Time) (bool, error)
	Runs   Runs
	// Journal opens the journal of the host changes and Changes the runner on it, whose registry holds the two actions of a
	// reaction and no other.
	Journal func() (*hostchange.Journal, error)
	Changes func(j *hostchange.Journal) *hostchange.Runner
	Now     func() time.Time
	// Log receives what was done or refused, and why.
	Log io.Writer
	// Allowed are the user IDs that may connect besides root.
	Allowed []uint32
	// LockWait replaces lockWait in tests.
	LockWait time.Duration
}

// ServeConn serves the one order of a connection of the socket and returns once it is done. It checks the caller again,
// next to the rights of the socket. The run goes on when the caller is gone.
func (r *Runner) ServeConn(ctx context.Context, conn *net.UnixConn) error {
	// A caller that never ends its order must not keep the process.
	_ = conn.SetReadDeadline(time.Now().Add(ReadTimeout))
	raw, err := io.ReadAll(io.LimitReader(conn, maxRequest+1))
	var resp response
	uid, uidErr := localipc.PeerUID(conn)
	var o Order
	switch {
	case uidErr != nil || uid != 0 && !slices.Contains(r.Allowed, uid):
		r.logf("refused a connection of a user who may not connect")
		resp.Error = CodeUnavailable
	case err != nil || len(raw) > maxRequest || decodeStrict(raw, &o) != nil:
		resp.Error = CodeInvalid
	default:
		resp = r.answer(ctx, o)
	}
	data, err := json.Marshal(resp)
	if err == nil {
		_ = conn.SetWriteDeadline(time.Now().Add(ReadTimeout))
		_, err = conn.Write(data)
	}
	return err
}

func (r *Runner) answer(ctx context.Context, o Order) response {
	out, err := r.React(ctx, o)
	if err == nil {
		return response{Outcome: &out}
	}
	code := CodeUnavailable
	var refused *Error
	switch {
	case errors.As(err, &refused):
		code = refused.Code
	case errors.Is(err, hostchange.ErrBusy):
		code = CodeBusy
	}
	r.logf("no reaction to the login of %q from %q: %s: %v", o.User, o.Address, code, err)
	return response{Error: code}
}

// React answers the suspicion the order names, if it is one. An error means that nothing was changed. Everything that can
// change while it waits is checked again under the lock of the journal, which every change of the host holds: once the
// switch is off, nothing runs any more.
func (r *Runner) React(ctx context.Context, o Order) (Outcome, error) {
	addr, err := o.addressOf()
	if err != nil {
		return Outcome{}, err
	}
	if _, err := r.check(addr, o.Time); err != nil {
		return Outcome{}, err
	}
	l, err := r.prove(ctx, o, addr)
	if err != nil {
		return Outcome{}, err
	}
	journal, err := r.Journal()
	if err != nil {
		return Outcome{}, err
	}
	wait := lockWait
	if r.LockWait > 0 {
		wait = r.LockWait
	}
	unlock, err := journal.LockWithin(wait)
	if err != nil {
		return Outcome{}, err
	}
	defer unlock()
	set, err := r.check(addr, o.Time)
	if err != nil {
		return Outcome{}, err
	}
	if err := r.Runs.Claim(l.key(), r.Now()); err != nil {
		return Outcome{}, err
	}
	return r.carryOut(ctx, r.Changes(journal), l, set.BlockTime), nil
}

// carryOut blocks the address and ends the session, in this order, so that the login does not come back in between. Each
// runs whatever became of the other.
func (r *Runner) carryOut(ctx context.Context, changes *hostchange.Runner, l login, long time.Duration) Outcome {
	seconds := int64(long / time.Second)
	out := Outcome{Seconds: seconds, Session: Step{State: StateNoSession}}
	begin := r.Now()
	blockCtx, cancel := context.WithTimeout(ctx, blockTimeout)
	out.Block = r.apply(blockCtx, changes, hostchange.ActionAddressBlock, l.addr.String(), fmt.Sprintf("%ds", seconds))
	cancel()
	if out.Block.State == StateDone {
		out.Until = begin.Add(long).UTC().Truncate(time.Second)
	}
	if l.Session != "" {
		out.SessionArgs = hostchange.SessionEndArgs(l.User, l.Session, l.SessionStart)
		out.Session = r.apply(ctx, changes, hostchange.ActionSessionEnd, out.SessionArgs...)
	}
	r.logf("reaction to the login of %q from %s: block for %s: %s, entry %q; end of the session %q: %s, entry %q", l.User, l.addr, long,
		out.Block.State, out.Block.JournalID, l.Session, out.Session.State, out.Session.JournalID)
	return out
}

func (r *Runner) apply(ctx context.Context, changes *hostchange.Runner, action string, args ...string) Step {
	res, err := changes.ApplyHeld(ctx, action, args, nil)
	step := Step{State: StateFailed, JournalID: res.Entry.ID}
	var refused *hostchange.RefusedError
	switch {
	case err == nil && res.Entry.Result == hostchange.ResultApplied:
		step.State = StateDone
	case errors.As(err, &refused) && refused.Moot:
		step.State = StateNothing
	}
	if err != nil || res.Entry.Error != "" || res.Warning != "" {
		r.logf("%s: error %v, %s, warning %s", action, err, res.Entry.Error, res.Warning)
	}
	return step
}

func (r *Runner) logf(format string, args ...any) {
	if r.Log != nil {
		_, _ = fmt.Fprintf(r.Log, format+"\n", args...)
	}
}
