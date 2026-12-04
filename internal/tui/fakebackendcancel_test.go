package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (f *fakeBackend) Cancel(ctx context.Context, stack string) (control.CancelResult, error) {
	if err := f.actCtx(ctx, "cancel", stack); err != nil {
		return control.CancelResult{}, err
	}
	return control.CancelResult{Stack: stack, Run: "20261030T150000Z-0000000b"}, nil
}
