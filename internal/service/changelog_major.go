package service

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// forStackKinds returns the notes up to the ceiling (unless majorOnly) followed by the notes above it up to the
// newest major version. The budget goes to the first ones first, so notes within the ceiling win.
func (c *changelogSource) forStackKinds(ctx context.Context, st stacks.Stack, check engine.UpdateCheck, majorOnly bool, budget *changelogBudget, skipWait bool) []control.ChangelogInfo {
	var out []control.ChangelogInfo
	f := c.fetcher(st.Name, skipWait) // one for both lists, so each image label is read once per answer
	if !majorOnly {
		out = updateNotes(ctx, f, st, check, budget)
	}
	return append(out, forMajor(ctx, f, st, check, budget)...)
}

// forMajor returns, per item with a newer major version, the notes after the selected version (or the current
// one if nothing within the ceiling is newer) up to and including that major version.
func forMajor(ctx context.Context, f *changelogFetcher, st stacks.Stack, check engine.UpdateCheck, budget *changelogBudget) []control.ChangelogInfo {
	var out []control.ChangelogInfo
	done := map[string]bool{}
	for _, it := range check.Items {
		if it.MajorAvailable == "" || done[it.Variable] {
			continue
		}
		done[it.Variable] = true
		from := it.Selected
		if from == "" {
			from = it.Current
		}
		info := f.info(ctx, st, it.Variable, it.Image, from, it.MajorAvailable, budget)
		info.Kind = control.ChangelogKindMajor
		out = append(out, info)
	}
	return out
}
