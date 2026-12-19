package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) StationAccess(ctx context.Context) (control.StationAccessInfo, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.StationAccessInfo, error) { return c.StationAccess(ctx) })
}

var _ tui.StationAccessBackend = (*engineBackend)(nil)
