package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) UpdatesSuggest(ctx context.Context, args control.UpdatesSuggestArgs) (control.UpdatesSuggestResult, error) {
	return onStack(b, ctx, args.Stack, func(c *tui.ChannelBackend) (control.UpdatesSuggestResult, error) {
		return c.UpdatesSuggest(ctx, args)
	})
}

var _ tui.SuggestBackend = (*engineBackend)(nil)

func (b *engineBackend) CheckSuggest(ctx context.Context, args control.CheckSuggestArgs) (control.CheckSuggestResult, error) {
	return onStack(b, ctx, args.Stack, func(c *tui.ChannelBackend) (control.CheckSuggestResult, error) {
		return c.CheckSuggest(ctx, args)
	})
}

var _ tui.CheckSuggestBackend = (*engineBackend)(nil)
