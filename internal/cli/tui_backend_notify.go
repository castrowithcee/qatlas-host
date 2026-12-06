package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) NotifySet(ctx context.Context, args control.NotifySetArgs) (control.NotifyChannelInfo, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.NotifyChannelInfo, error) { return c.NotifySet(ctx, args) })
}

func (b *engineBackend) NotifyFollow(ctx context.Context) (control.NotifyFollowInfo, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.NotifyFollowInfo, error) { return c.NotifyFollow(ctx) })
}

func (b *engineBackend) NotifyFollowSet(ctx context.Context, follow bool) (control.NotifyFollowInfo, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.NotifyFollowInfo, error) { return c.NotifyFollowSet(ctx, follow) })
}
