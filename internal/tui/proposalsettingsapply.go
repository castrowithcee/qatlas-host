package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// applySettingsProposal writes what the approved proposal changes: the settings are read again, a section the
// proposal names that changed since it was submitted refuses for good, and the current settings with the named
// sections replaced are written through the call the forms use.
func applySettingsProposal(ctx context.Context, b Backend, c control.ProposalStackSettings) (control.StackSettingsSetResult, error) {
	cur, err := b.StackSettings(ctx, c.Stack)
	if err != nil {
		return control.StackSettingsSetResult{}, err
	}
	stale, err := c.Stale(cur.Settings)
	if err != nil {
		return control.StackSettingsSetResult{}, err
	}
	if stale != "" {
		return control.StackSettingsSetResult{}, &control.StaleSectionError{Section: stale}
	}
	merged, err := c.Merge(cur.Settings)
	if err != nil {
		return control.StackSettingsSetResult{}, err
	}
	return b.StackSettingsSet(ctx, c.Stack, merged)
}
