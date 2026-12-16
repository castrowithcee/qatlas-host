package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackmove"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// StackMoveCheck is 'qhost stack move-check': the answer of the service with what the host adds to it.
func (b *engineBackend) StackMoveCheck(ctx context.Context, stack string) (control.StackMoveCheckResult, error) {
	res, err := onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.StackMoveCheckResult, error) { return c.StackMoveCheck(ctx, stack) })
	if err != nil {
		return res, err
	}
	return stackmove.System(readHooks).Add(res), nil
}

var _ tui.MoveCheckBackend = (*engineBackend)(nil)
