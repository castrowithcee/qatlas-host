package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) StackNetwork(ctx context.Context, stack string) (control.StackNetworkResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.StackNetworkResult, error) { return c.StackNetwork(ctx, stack) })
}

var _ tui.NetworkBackend = (*engineBackend)(nil)
