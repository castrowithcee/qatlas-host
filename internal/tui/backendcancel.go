package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// CancelBackend is what ending the run of a stack needs of a Backend. Cancel returns at once, without waiting for
// the run to end. Every Backend of the interface has it.
type CancelBackend interface {
	Cancel(ctx context.Context, stack string) (control.CancelResult, error)
}

var _ CancelBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) Cancel(ctx context.Context, stack string) (res control.CancelResult, err error) {
	err = b.call(ctx, control.CancelCommand, control.CancelArgs{Stack: stack}, &res)
	return res, err
}
