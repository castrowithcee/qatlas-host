package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// HookAdd does what 'sudo qhost hook add' does; the stack must exist in the engine the call names.
func (b *engineBackend) HookAdd(ctx context.Context, stack string) (tui.HookAddResult, error) {
	if _, err := deploySetup.host.ReadHooks(); err != nil {
		return tui.HookAddResult{}, routeFailure(hookFailure(err))
	}
	t, err := b.locateTarget(ctx, stackItem(stack))
	if err != nil {
		return tui.HookAddResult{}, err
	}
	id, secret, listen, err := appendHook(stack, hookInstance(t))
	_ = recordLocalCtx(ctx, control.LocalHookAdd, err)
	if err != nil {
		return tui.HookAddResult{}, routeFailure(err)
	}
	return tui.HookAddResult{ID: id, Listen: listen, Path: "/hook/" + secret}, nil
}

// HookRemove does what 'sudo qhost hook remove' does.
func (b *engineBackend) HookRemove(ctx context.Context, id string) error {
	err := removeHook(id)
	_ = recordLocalCtx(ctx, control.LocalHookRemove, err)
	return routeFailure(err)
}
