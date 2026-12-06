package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// NotifyFollowBackend, which a Backend may also implement, reads whether the deploy service follows the channels of the host and switches it.
type NotifyFollowBackend interface {
	NotifyFollow(ctx context.Context) (control.NotifyFollowInfo, error)
	NotifyFollowSet(ctx context.Context, follow bool) (control.NotifyFollowInfo, error)
}

func (b *ChannelBackend) VaultStatus(ctx context.Context) (res control.VaultStatusResult, err error) {
	err = b.call(ctx, control.VaultStatusCommand, nil, &res)
	return res, err
}

func (b *ChannelBackend) NotifySet(ctx context.Context, args control.NotifySetArgs) (res control.NotifyChannelInfo, err error) {
	err = b.call(ctx, control.NotifySetCommand, args, &res)
	return res, err
}

func (b *ChannelBackend) NotifyFollow(ctx context.Context) (res control.NotifyFollowInfo, err error) {
	err = b.call(ctx, control.NotifyFollowShowCommand, nil, &res)
	return res, err
}

func (b *ChannelBackend) NotifyFollowSet(ctx context.Context, follow bool) (res control.NotifyFollowInfo, err error) {
	err = b.call(ctx, control.NotifyFollowSetCommand, control.NotifyFollowArgs{FollowHost: &follow}, &res)
	return res, err
}

// NotifyFollowAllow lists a rootless instance, by user, at the host service as one that may follow the channels of
// the host, or takes it off the list.
func (b *ChannelBackend) NotifyFollowAllow(ctx context.Context, user string, allowed bool) error {
	return b.call(ctx, control.NotifyFollowAllowCommand, control.NotifyFollowAllowArgs{User: user, Allowed: &allowed},
		&control.NotifyFollowAllowedResult{})
}
