package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) StackSizes(ctx context.Context, stack string) (control.StackSizeResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.StackSizeResult, error) { return c.StackSizes(ctx, stack) })
}

var _ tui.SizeBackend = (*engineBackend)(nil)
