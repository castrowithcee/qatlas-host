package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// MoveCheckBackend is what the move check of the stack detail needs of a Backend: the report of
// 'qhost stack move-check'. It only reads.
type MoveCheckBackend interface {
	StackMoveCheck(ctx context.Context, stack string) (control.StackMoveCheckResult, error)
}

var _ MoveCheckBackend = (*ChannelBackend)(nil)

// StackMoveCheck asks the service; what only the host can read is added by the caller.
func (b *ChannelBackend) StackMoveCheck(ctx context.Context, stack string) (res control.StackMoveCheckResult, err error) {
	err = b.call(ctx, control.StackMoveCheckCommand, control.StackMoveCheckArgs{Stack: stack}, &res)
	return res, err
}
