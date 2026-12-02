package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// SizeBackend is what the Size section of the stack detail needs of a Backend: the stored measurement of one
// stack. It never measures.
type SizeBackend interface {
	StackSizes(ctx context.Context, stack string) (control.StackSizeResult, error)
}

var _ SizeBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) StackSizes(ctx context.Context, stack string) (res control.StackSizeResult, err error) {
	err = b.call(ctx, control.StackSizeGetCommand, control.StackSizeArgs{Stack: stack}, &res)
	return res, err
}
