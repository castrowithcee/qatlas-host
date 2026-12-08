package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// NetworkBackend is what the Network section of the stack detail needs of a Backend: the state of the join of
// one stack to its proxy network, read through the same command as 'qhost stack network show'. It changes nothing.
type NetworkBackend interface {
	StackNetwork(ctx context.Context, stack string) (control.StackNetworkResult, error)
}

var _ NetworkBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) StackNetwork(ctx context.Context, stack string) (res control.StackNetworkResult, err error) {
	err = b.call(ctx, control.StackNetworkShowCommand, control.StackNetworkArgs{Stack: stack}, &res)
	return res, err
}
