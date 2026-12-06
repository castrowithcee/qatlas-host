package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (b *ChannelBackend) VaultStatus(ctx context.Context) (res control.VaultStatusResult, err error) {
	err = b.call(ctx, control.VaultStatusCommand, nil, &res)
	return res, err
}

func (b *ChannelBackend) NotifySet(ctx context.Context, args control.NotifySetArgs) (res control.NotifyChannelInfo, err error) {
	err = b.call(ctx, control.NotifySetCommand, args, &res)
	return res, err
}
