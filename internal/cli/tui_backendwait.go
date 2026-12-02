package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

var _ tui.ChangeWaiter = (*engineBackend)(nil)

// WaitChange waits at the service of the engine tui.WithEngine names.
func (b *engineBackend) WaitChange(ctx context.Context, since uint64) (control.ChangesWaitResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.ChangesWaitResult, error) { return c.WaitChange(ctx, since) })
}
