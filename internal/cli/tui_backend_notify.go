package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) NotifySet(ctx context.Context, args control.NotifySetArgs) (control.NotifyChannelInfo, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.NotifyChannelInfo, error) { return c.NotifySet(ctx, args) })
}
