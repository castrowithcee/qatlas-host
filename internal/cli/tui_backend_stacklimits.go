package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

var _ tui.StackLimitsBackend = (*engineBackend)(nil)

func (b *engineBackend) StackLimits(ctx context.Context, args control.StackLimitsShowArgs) (control.StackLimitsResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.StackLimitsResult, error) { return c.StackLimits(ctx, args) })
}

func (b *engineBackend) StackLimitsSet(ctx context.Context, args control.StackLimitsSetArgs) (control.StackLimitsResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.StackLimitsResult, error) { return c.StackLimitsSet(ctx, args) })
}

func (b *engineBackend) HeldStacks(ctx context.Context) (control.HeldStacksResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.HeldStacksResult, error) { return c.HeldStacks(ctx) })
}

func (b *engineBackend) AdmitStacks(ctx context.Context, args control.AdmitStacksArgs) (control.AdmitStacksResult, error) {
	return onInstance(b, ctx, func(c *tui.ChannelBackend) (control.AdmitStacksResult, error) { return c.AdmitStacks(ctx, args) })
}
