package engine

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ErrNotReady is what Deployer.Check returns, wrapped, when the containers run but the HTTP check stayed red
// until its timeout. A container failure never matches it.
var ErrNotReady = errors.New("the stack is started but not ready")

// check is the check step. A check that only the HTTP probe fails until its timeout is no failure: the stack
// runs, so the run ends not-ready, with the cause kept, instead of rolling back. Any other error is returned.
func (r *run) check(ctx context.Context, st stacks.Stack, out *outcome) error {
	err := r.step("check", func() error { return r.e.cfg.Deployer.Check(ctx, st, r.log) })
	switch {
	case err == nil:
		out.result = ResultSucceeded
	case errors.Is(err, ErrNotReady):
		r.log.Printf("started, not ready")
		out.result, out.cause = ResultNotReady, err
		return nil
	}
	return err
}

// rolledOut tells whether a run with this result left its commit deployed with the stack started.
func rolledOut(result string) bool { return result == ResultSucceeded || result == ResultNotReady }
