package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) ContainerMetricsSettings(ctx context.Context) (control.ContainerMetricsSettings, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.ContainerMetricsSettings, error) {
		return c.ContainerMetricsSettings(ctx)
	})
}

var _ tui.ContainerMetricsBackend = (*engineBackend)(nil)
