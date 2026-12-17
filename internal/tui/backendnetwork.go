package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// NetworkBackend is what the Network section of the stack detail needs of a Backend: the state of the join of
// one stack to its proxy network, read through the same command as 'qhost stack network show', and the three
// changes of it, which are the commands of 'qhost stack network join', 'leave' and 'adopt'. None starts a run.
type NetworkBackend interface {
	StackNetwork(ctx context.Context, stack string) (control.StackNetworkResult, error)
	StackNetworkJoin(ctx context.Context, stack, service string) (control.StackNetworkResult, error)
	StackNetworkLeave(ctx context.Context, stack, service string) (control.StackNetworkResult, error)
	StackNetworkAdopt(ctx context.Context, stack, service string) (control.StackNetworkResult, error)
}

var _ NetworkBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) networkCall(ctx context.Context, command, stack, service string) (res control.StackNetworkResult, err error) {
	err = b.call(ctx, command, control.StackNetworkArgs{Stack: stack, Service: service}, &res)
	return res, err
}

func (b *ChannelBackend) StackNetwork(ctx context.Context, stack string) (control.StackNetworkResult, error) {
	return b.networkCall(ctx, control.StackNetworkShowCommand, stack, "")
}

func (b *ChannelBackend) StackNetworkJoin(ctx context.Context, stack, service string) (control.StackNetworkResult, error) {
	return b.networkCall(ctx, control.StackNetworkJoinCommand, stack, service)
}

func (b *ChannelBackend) StackNetworkLeave(ctx context.Context, stack, service string) (control.StackNetworkResult, error) {
	return b.networkCall(ctx, control.StackNetworkLeaveCommand, stack, service)
}

func (b *ChannelBackend) StackNetworkAdopt(ctx context.Context, stack, service string) (control.StackNetworkResult, error) {
	return b.networkCall(ctx, control.StackNetworkAdoptCommand, stack, service)
}
