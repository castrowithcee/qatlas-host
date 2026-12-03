package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// SuggestBackend is what the update rules form needs to propose a tag filter and to preview one. It only reads.
// A Backend without it leaves the form without proposals and previews.
type SuggestBackend interface {
	UpdatesSuggest(ctx context.Context, args control.UpdatesSuggestArgs) (control.UpdatesSuggestResult, error)
}

var _ SuggestBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) UpdatesSuggest(ctx context.Context, args control.UpdatesSuggestArgs) (res control.UpdatesSuggestResult, err error) {
	err = client.Do(ctx, b.endpoint, control.SuggestTimeout+client.CallTimeout, control.UpdatesSuggestCommand, args, &res)
	return res, err
}

// CheckSuggestBackend is what the check form needs to propose an HTTP check and to ask it once. It only reads.
// A Backend without it leaves the form without a proposal.
type CheckSuggestBackend interface {
	CheckSuggest(ctx context.Context, args control.CheckSuggestArgs) (control.CheckSuggestResult, error)
}

var _ CheckSuggestBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) CheckSuggest(ctx context.Context, args control.CheckSuggestArgs) (res control.CheckSuggestResult, err error) {
	err = client.Do(ctx, b.endpoint, control.CheckSuggestTimeout+client.CallTimeout, control.CheckSuggestCommand, args, &res)
	return res, err
}
