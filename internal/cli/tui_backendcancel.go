package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) Cancel(ctx context.Context, stack string) (control.CancelResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.CancelResult, error) { return c.Cancel(ctx, stack) })
}

var _ tui.CancelBackend = (*engineBackend)(nil)
