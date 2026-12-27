package engine

import (
	"context"
	"errors"
	"fmt"
)

// fail ends a run whose step failed: it names the step, and rolls back to the deployed state when there is one.
// A run that ran out of time or that Cancel ended rolls back like any failed run, with its own reason in the
// revert commit. From here on Cancel is refused.
func (r *run) fail(ctx context.Context, out outcome, failedAt string, err error, backupID, noData string, started bool) outcome {
	r.rollingBack()
	log := r.log
	out.cause = fmt.Errorf("%s: %w", failedAt, err)
	r.untouched = failedAt == "stop" || failedAt == "backup"

	if r.deployed == "" {
		// Nothing to go back to: the new stack is stopped and the commit is marked failed.
		log.Step("rollback")
		log.Printf("not possible: the stack was never deployed")
		r.stopAfterFailure()
		out.result = ResultFailed
		return out
	}
	if r.e.base.Err() != nil {
		out.result, out.rollbackErr = ResultRollbackFailed, errors.New("the service stopped during the run; no rollback was attempted")
		log.Printf("%v", out.rollbackErr)
		return out
	}
	// The rollback has a time limit of its own: the run's may be what the failed step used up.
	rctx, cancel := context.WithTimeout(r.e.base, r.e.cfg.RunTimeout)
	defer cancel()
	skip := noData
	if skip == "" && !started {
		skip = "the new version was never started, so the data is unchanged"
	}
	reason := fmt.Sprintf("run %s failed at the %s step", r.rec.ID, failedAt)
	switch {
	case r.expired(ctx):
		reason = fmt.Sprintf("run %s exceeded its time limit of %s at the %s step", r.rec.ID, r.limitText(), failedAt)
	case r.e.wasCancelled(ctx):
		reason = fmt.Sprintf("run %s was cancelled at the %s step", r.rec.ID, failedAt)
	}
	at, rerr := r.rollback(rctx, reason, backupID, skip)
	if rerr != nil {
		out.result, out.rollbackErr = ResultRollbackFailed, rerr
		log.Printf("rollback failed: %v", rerr)
		r.stopAfterFailure()
		return out
	}
	out.result, out.at = ResultRolledBack, at
	return out
}
