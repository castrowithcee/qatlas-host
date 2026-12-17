package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

type networkResult = control.StackNetworkResult

func (b *engineBackend) StackNetwork(ctx context.Context, stack string) (networkResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (networkResult, error) { return c.StackNetwork(ctx, stack) })
}

func (b *engineBackend) StackNetworkJoin(ctx context.Context, stack, service string) (networkResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (networkResult, error) { return c.StackNetworkJoin(ctx, stack, service) })
}

func (b *engineBackend) StackNetworkLeave(ctx context.Context, stack, service string) (networkResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (networkResult, error) { return c.StackNetworkLeave(ctx, stack, service) })
}

func (b *engineBackend) StackNetworkAdopt(ctx context.Context, stack, service string) (networkResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (networkResult, error) { return c.StackNetworkAdopt(ctx, stack, service) })
}

var _ tui.NetworkBackend = (*engineBackend)(nil)
