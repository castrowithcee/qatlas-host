package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) ContainerStats(ctx context.Context, args control.ContainerStatsArgs) (control.ContainerStatsResult, error) {
	return onStack(b, ctx, args.Stack, func(c *tui.ChannelBackend) (control.ContainerStatsResult, error) {
		return c.ContainerStats(ctx, args)
	})
}

var _ tui.ContainerStatsBackend = (*engineBackend)(nil)
