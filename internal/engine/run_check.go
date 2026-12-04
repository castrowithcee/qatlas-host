package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ErrNotReady is what Deployer.Check returns, wrapped, when the containers run but the HTTP check stayed red
// until its time ran out. A container failure never matches it.
var ErrNotReady = errors.New("the stack is started but not ready")

// check is the check step. A check that only the HTTP probe fails until its time ran out is no failure: the stack
// runs, so the run ends not-ready, with the cause kept, instead of rolling back. Any other error is returned, as
// is a check that Cancel cut short.
func (r *run) check(ctx context.Context, st stacks.Stack, out *outcome) error {
	err := r.step("check", func() error { return r.e.cfg.Deployer.Check(ctx, st, r.log) })
	switch {
	case err == nil:
		out.result = ResultSucceeded
	case errors.Is(err, ErrNotReady) && !r.e.wasCancelled(ctx):
		r.log.Printf("started, not ready")
		out.result, out.cause = ResultNotReady, err
		return nil
	}
	return err
}

// LongestRunTimeout is the most a run may take: the longest limit a stack may set plus the longest wait for
// readiness an HTTP check may set.
const LongestRunTimeout = stacks.MaxRunLimit + stacks.MaxReadyWithin

// CauseTimeout is the Cause of the events of a run that ran out of time; the notifier uses the same word.
const CauseTimeout = "timeout"

// timeLimit is the time one run may take: the limit of the stack (of the engine for a stack without settings)
// plus the time the stack's HTTP check waits for the answer, which the limit must not eat.
func (r *run) timeLimit() time.Duration {
	limit := r.e.cfg.RunTimeout
	if r.st.Rules != nil {
		if l := r.st.Rules.Update.RunLimit; l > 0 {
			limit = l
		}
		if r.st.Rules.Check.HTTP != nil {
			limit += r.st.Rules.Check.HTTP.ReadyWithin
		}
	}
	return limit
}

// limitText is the time limit of the run for a message, without the fractions of a second.
func (r *run) limitText() string {
	if l := r.timeLimit(); l >= time.Second {
		return l.Round(time.Second).String()
	}
	return r.timeLimit().String()
}

// expired tells whether the run ran out of its time limit, not whether the service is stopping.
func (r *run) expired(ctx context.Context) bool {
	return errors.Is(ctx.Err(), context.DeadlineExceeded) && r.e.base.Err() == nil
}

// timedOut marks a failed run that ran out of time: its reason names the limit, so the log, the records and
// the notification say why the run ended.
func (r *run) timedOut(ctx context.Context, out outcome) outcome {
	if out.cause == nil || out.timeout || !r.expired(ctx) {
		return out
	}
	switch out.result {
	case ResultFailed, ResultRolledBack, ResultRollbackFailed:
		out.timeout = true
		out.cause = fmt.Errorf("%s: the run exceeded its time limit of %s: %w", CauseTimeout, r.limitText(), out.cause)
	}
	return out
}

// rolledOut tells whether a run with this result left its commit deployed with the stack started.
func rolledOut(result string) bool { return result == ResultSucceeded || result == ResultNotReady }
