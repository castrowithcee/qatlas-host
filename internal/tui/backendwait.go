package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var _ ChangeWaiter = (*ChannelBackend)(nil)

// WaitChange waits at the one service for a change since the version given. The service answers within
// control.ChangesWaitMax, well before the call timeout.
func (b *ChannelBackend) WaitChange(ctx context.Context, since uint64) (res control.ChangesWaitResult, err error) {
	err = b.call(ctx, control.ChangesWaitCommand, control.ChangesWaitArgs{Since: since}, &res)
	return res, err
}
