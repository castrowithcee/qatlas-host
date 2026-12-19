package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// StationAccessBackend is what Host > Control stations needs of a Backend: whether the deploy service of an instance
// answers control stations about its stacks. A Backend without it shows no switch.
type StationAccessBackend interface {
	StationAccess(ctx context.Context) (control.StationAccessInfo, error)
}

var _ StationAccessBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) StationAccess(ctx context.Context) (res control.StationAccessInfo, err error) {
	err = b.call(ctx, control.StationAccessShowCommand, nil, &res)
	return res, err
}
