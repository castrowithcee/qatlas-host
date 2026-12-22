package hostchange

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"time"
)

// Bounds of the deadline after which a change is taken back. The lower one leaves time to log in anew; the upper one
// keeps a forgotten order from acting on a host that has long moved on.
const (
	MinRevertAfter = time.Minute
	MaxRevertAfter = 24 * time.Hour
)

// Refusals of RevertDue and Confirm.
var (
	ErrNoOpenRevert = errors.New("the change has no open deadline")
	ErrRevertNotDue = errors.New("the deadline of the change has not passed yet")
	ErrNoNewLogin   = errors.New("only a login that began after the change can confirm it")
)

// CheckRevertAfter refuses a deadline outside the bounds, one on a change that cannot be undone exactly, and a change
// that needs a deadline without one.
func CheckRevertAfter(p Plan) error {
	switch {
	case p.RevertAfter == 0 && p.NeedsRevertAfter:
		return Argf("this change runs only with a deadline (--revert-after, for example 10m), so that it is taken back unless a new login confirms it")
	case p.RevertAfter == 0:
		return nil
	case p.RevertAfter < MinRevertAfter || p.RevertAfter > MaxRevertAfter:
		return Argf("the deadline to take the change back must be between %s and %s", MinRevertAfter, MaxRevertAfter)
	case p.NotReversible != "":
		return Argf("this change cannot be taken back after a deadline: %s", p.NotReversible)
	}
	return nil
}

// revertTime is the deadline in whole seconds, never earlier than after, because the order names it to the second.
func revertTime(now time.Time, after time.Duration) time.Time {
	return now.UTC().Add(after + time.Second - 1).Truncate(time.Second)
}

// RevertDue takes back the change of a journal entry whose deadline has passed and that was neither confirmed nor
// undone, the same way as Undo. It refuses an entry without an open deadline and one whose deadline lies ahead.
func (r *Runner) RevertDue(ctx context.Context, journalID string) (Result, error) {
	unlock, err := r.Journal.Lock()
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	e, err := r.Journal.Get(journalID)
	switch {
	case errors.Is(err, ErrNoEntry) || err == nil && !e.RevertOpen():
		return Result{}, ErrNoOpenRevert
	case err != nil:
		return Result{}, err
	case r.Now().Before(e.RevertAt):
		return Result{}, ErrRevertNotDue
	}
	res, err := r.undoLocked(ctx, journalID, true)
	if err != nil {
		r.recordRevertError(e)
	}
	return res, err
}

// recordRevertError reports a take-back that failed before it left an entry of its own, so that the admin hears of
// it. The audit entry carries no text of the error; that stays in the log of the root helper.
func (r *Runner) recordRevertError(e Entry) {
	if r.Record == nil {
		return
	}
	id, err := newID(r.Now().UTC())
	if err != nil {
		return
	}
	_ = r.Record(AuditEntry{ID: id, Time: r.Now().UTC(), Action: e.Action, Result: ResultFailed, SudoUID: r.SudoUID,
		UndoOf: e.ID, Deadline: true, TakenBack: e.Sentence})
}

// Confirm marks the open deadline of a journal entry as confirmed, so that the root helper no longer takes the change
// back. loginStart tells when the login of the caller began; it must lie after the moment the change stood, because
// only a new login shows that logging in still works. It refuses an entry without an open deadline, and with
// ErrNoNewLogin a login that began earlier or cannot be found.
func (r *Runner) Confirm(journalID string, loginStart func() (time.Time, error)) (Entry, error) {
	unlock, err := r.Journal.Lock()
	if err != nil {
		return Entry{}, err
	}
	defer unlock()
	e, err := r.Journal.Get(journalID)
	switch {
	case errors.Is(err, ErrNoEntry) || err == nil && !e.RevertOpen():
		return Entry{}, ErrNoOpenRevert
	case err != nil:
		return Entry{}, err
	case loginStart == nil:
		return Entry{}, fmt.Errorf("%w: there is no way to find the login", ErrNoNewLogin)
	}
	began, err := loginStart()
	if err != nil {
		return Entry{}, fmt.Errorf("%w: %w", ErrNoNewLogin, err)
	}
	stood := e.RevertOrderedAt
	if stood.Before(e.Time) {
		stood = e.Time
	}
	if !began.After(stood) {
		return Entry{}, fmt.Errorf("%w: this login began at %s, the change stood at %s", ErrNoNewLogin,
			began.UTC().Format(time.RFC3339), stood.UTC().Format(time.RFC3339))
	}
	if err := r.confirmPort(e); err != nil {
		return Entry{}, err
	}
	if err := r.confirmVPNLogin(e); err != nil {
		return Entry{}, err
	}
	e.ConfirmedAt = r.Now().UTC()
	forget := forgetConfirmedKeys(&e)
	if err := r.Journal.Write(e); err != nil {
		return Entry{}, err
	}
	if err := forget(); err != nil {
		return Entry{}, fmt.Errorf("the change is confirmed and stays, but its private folder does not go: %w", err)
	}
	return e, nil
}

// confirmPort refuses to confirm a change of the SSH port from a login that did not come in on the new port, because
// only such a login shows that the new port can be reached, also through a firewall of the provider.
func (r *Runner) confirmPort(e Entry) error {
	if e.Action != ActionSSHPort || len(e.Args) != 1 {
		return nil
	}
	want, err := strconv.Atoi(e.Args[0])
	if err != nil {
		return fmt.Errorf("the change names no port: %q", e.Args[0])
	}
	if r.LoginPort == nil {
		return fmt.Errorf("%w: there is no way to find the port of the login", ErrNoNewLogin)
	}
	got, err := r.LoginPort()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoNewLogin, err)
	}
	if got != want {
		return fmt.Errorf("%w: this login came in on port %d; only a login on the new port %d shows that it can be reached", ErrNoNewLogin, got, want)
	}
	return nil
}

// confirmVPNLogin refuses to confirm the closing of SSH from a login that did not come through the VPN, because only
// such a login shows that SSH can still be reached once it is closed to the outside.
func (r *Runner) confirmVPNLogin(e Entry) error {
	if e.Action != ActionSSHCloseExternal || len(e.Args) != 1 {
		return nil
	}
	network, err := netip.ParsePrefix(e.Args[0])
	if err != nil {
		return fmt.Errorf("the change names no network: %q", e.Args[0])
	}
	if r.LoginAddr == nil {
		return fmt.Errorf("%w: there is no way to find the address of the login", ErrNoNewLogin)
	}
	from, err := r.LoginAddr()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoNewLogin, err)
	}
	if !network.Contains(from) {
		return fmt.Errorf("%w: this login came from %s, which is outside the network of the VPN %s; only a login through the VPN shows that SSH can still be reached after it was closed to the outside",
			ErrNoNewLogin, from, network)
	}
	return nil
}
