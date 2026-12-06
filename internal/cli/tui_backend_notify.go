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
	t, err := folders.instanceEngine(tui.EngineOf(ctx))
	if err != nil {
		return control.NotifyFollowInfo{}, routeFailure(err)
	}
	user := ""
	if t.inst != nil {
		user = t.inst.User()
	}
	return switchFollow(user, follow,
		func(allowed bool) error {
			return b.channel(engineTarget{host: true}).NotifyFollowAllow(ctx, user, allowed)
		},
		func(on bool) (control.NotifyFollowInfo, error) { return b.channel(t).NotifyFollowSet(ctx, on) })
}
