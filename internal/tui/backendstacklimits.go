package tui

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// StackLimitsBackend is what the interface needs of a Backend for the limits of the stacks that Git brings in and for
// the new stacks they hold back. Every call goes to one deploy service. The reads need no root; root alone sets a
// limit and lets stacks in, so without root the interface runs the public command through sudo.
type StackLimitsBackend interface {
	StackLimits(ctx context.Context, args control.StackLimitsShowArgs) (control.StackLimitsResult, error)
	StackLimitsSet(ctx context.Context, args control.StackLimitsSetArgs) (control.StackLimitsResult, error)
	HeldStacks(ctx context.Context) (control.HeldStacksResult, error)
	AdmitStacks(ctx context.Context, args control.AdmitStacksArgs) (control.AdmitStacksResult, error)
}

var _ StackLimitsBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) StackLimits(ctx context.Context, args control.StackLimitsShowArgs) (res control.StackLimitsResult, err error) {
	err = b.call(ctx, control.StackLimitsShowCommand, args, &res)
	return res, err
}

func (b *ChannelBackend) StackLimitsSet(ctx context.Context, args control.StackLimitsSetArgs) (res control.StackLimitsResult, err error) {
	err = b.call(ctx, control.StackLimitsSetCommand, args, &res)
	return res, err
}

func (b *ChannelBackend) HeldStacks(ctx context.Context) (res control.HeldStacksResult, err error) {
	err = b.call(ctx, control.HeldStacksCommand, nil, &res)
	return res, err
}

func (b *ChannelBackend) AdmitStacks(ctx context.Context, args control.AdmitStacksArgs) (res control.AdmitStacksResult, err error) {
	err = b.call(ctx, control.AdmitStacksCommand, args, &res)
	return res, err
}

// refusedWith reports whether the service refused a call with code.
func refusedWith(err error, code string) bool {
	var remote *control.Error
	return errors.As(err, &remote) && remote.Code == code
}
