package hostchange

import (
	"context"
	"errors"
	"time"
)

// Bounds of the deadline after which a change is taken back. The lower one leaves time to log in anew; the upper one
// keeps a forgotten order from acting on a host that has long moved on.
const (
	MinRevertAfter = time.Minute
	MaxRevertAfter = 24 * time.Hour
)

// Refusals of RevertDue.
var (
	ErrNoOpenRevert = errors.New("the change has no open deadline")
	ErrRevertNotDue = errors.New("the deadline of the change has not passed yet")
)

// CheckRevertAfter refuses a deadline outside the bounds and one on a change that cannot be undone exactly.
func CheckRevertAfter(p Plan) error {
	switch {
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
	return r.undoLocked(ctx, journalID)
}
