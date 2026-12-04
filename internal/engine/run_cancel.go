package engine

import (
	"context"
	"errors"
	"fmt"
)

// Refusals of Cancel.
var (
	// ErrNoRun means the stack has no run that waits for its turn or works; other work that holds the stack,
	// such as a backup, cannot be cancelled.
	ErrNoRun = errors.New("the stack has no run in progress")
	// ErrRollbackRunning means the run rolls back already, or is the rollback of an update under observation; a
	// rollback always runs to its end.
	ErrRollbackRunning = errors.New("rollback in progress")
)

// CauseCancelled is the Cause of the events of a run that Cancel ended, and the start of its reason; the
// notifier uses the same word.
const CauseCancelled = "cancelled"

// errCancelled is the cause of the context of a run that Cancel ended.
var errCancelled = errors.New("the run was cancelled")

// stopper ends the run of a stack, or the steps of an update, promotion or return, while they wait for their
// turn or work. The rollback of a run has a context of its own and is not ended by it.
type stopper struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	// rollback says the run rolls back and Cancel is refused; guarded by Engine.mu.
	rollback bool
}

// Cancel ends the run of the stack that waits for its turn or works, and the later steps of an update. A run
// still in line ends failed without touching the stack, one in its data directory check or pull ends failed
// with the stack unchanged, and one that got to stopping the stack or further rolls back as after a failure;
// no version is locked for it, but its commit counts as failed, as after any failure. Its reason starts with
// CauseCancelled. Cancel does not wait for the end and returns the id of the run, empty while an update step
// waits for its turn or between two steps. ErrNoRun when no run is in progress, ErrRollbackRunning while it rolls
// back.
func (e *Engine) Cancel(stack string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.stops[stack]
	switch {
	case s == nil:
		return "", ErrNoRun
	case s.rollback:
		return "", ErrRollbackRunning
	}
	s.cancel(errCancelled)
	return e.runs[stack], nil
}

// Close cancels the active runs, waits for them and refuses further runs. It is safe to call twice.
func (e *Engine) Close() {
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
	e.cancel()
	e.wg.Wait()
}

// arm gives the run of the stack a context below the engine's that Cancel ends; with rollback Cancel is refused
// from the start. The caller holds mu.
func (e *Engine) arm(stack string, rollback bool) *stopper {
	ctx, cancel := context.WithCancelCause(e.base)
	s := &stopper{ctx: ctx, cancel: cancel, rollback: rollback}
	e.stops[stack] = s
	return s
}

// stepStopper is the stopper of an update, promotion or return: the first step makes it, the later steps share
// it, so Cancel also ends the steps still to come.
func (e *Engine) stepStopper(stack string) *stopper {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s := e.stops[stack]; s != nil {
		return s
	}
	return e.arm(stack, false)
}

// disarm drops the stopper of the stack once its slot is free. The caller holds mu.
func (e *Engine) disarm(stack string) {
	if s := e.stops[stack]; s != nil {
		s.cancel(nil)
		delete(e.stops, stack)
	}
}

// rollingBack refuses Cancel from now on: the run rolls back.
func (r *run) rollingBack() {
	r.e.mu.Lock()
	r.stop.rollback = true
	r.e.mu.Unlock()
}

// wasCancelled tells whether ctx ended through Cancel, not through the engine closing or a time limit.
func (e *Engine) wasCancelled(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), errCancelled) && e.base.Err() == nil
}

// cancelledInLine tells whether err is the wait of a run for its turn that Cancel ended.
func (e *Engine) cancelledInLine(ctx context.Context, err error) bool {
	return errors.Is(err, errNotBegun) && e.wasCancelled(ctx)
}

// unbegunOutcome is the outcome of a run that Cancel took out of the line: nothing was changed.
func (r *run) unbegunOutcome() outcome {
	r.cancelled = true
	return outcome{result: ResultFailed,
		cause: fmt.Errorf("%s: the run was cancelled before it began; nothing was changed", CauseCancelled)}
}

// cancelledOut marks a failed run that Cancel ended, as timedOut marks one that ran out of time, so the log, the
// records and the notification name the reason.
func (r *run) cancelledOut(ctx context.Context, out outcome) outcome {
	if out.cause == nil || out.timeout || !r.e.wasCancelled(ctx) {
		return out
	}
	switch out.result {
	case ResultFailed, ResultRolledBack, ResultRollbackFailed:
		r.cancelled = true
		out.cause = fmt.Errorf("%s: %w: %w", CauseCancelled, errCancelled, out.cause)
	}
	return out
}

// stopFailed ends a run whose stop before the backup failed. A stop that Cancel cut short may have stopped part
// of the stack, so the run rolls back as after a later step; any other failure ends it failed.
func (r *run) stopFailed(ctx context.Context, err error) outcome {
	if !r.e.wasCancelled(ctx) {
		return outcome{result: ResultFailed, cause: fmt.Errorf("stop: %w", err)}
	}
	return r.fail(ctx, outcome{}, "stop", err, "", "the run was cancelled before its backup", false)
}
