package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) StackStart(ctx context.Context, stack string, recreate bool) (control.StackActionResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.StackActionResult, error) {
		return c.StackStart(ctx, stack, recreate)
	})
}

func (b *engineBackend) StackStop(ctx context.Context, stack string) (control.StackActionResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.StackActionResult, error) { return c.StackStop(ctx, stack) })
}

func (b *engineBackend) StackRestart(ctx context.Context, stack string) (control.StackActionResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.StackActionResult, error) { return c.StackRestart(ctx, stack) })
}
