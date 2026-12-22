package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

func (b *engineBackend) GrantList(ctx context.Context, stack string) (control.GrantListResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.GrantListResult, error) { return c.GrantList(ctx, stack) })
}

// StationStacks asks every deploy service of the host; one that does not answer is named, not left out silently.
func (b *engineBackend) StationStacks(ctx context.Context, station string) (tui.StationStacks, error) {
	g, err := gather[control.GrantListResult](ctx, b, control.GrantListCommand, control.GrantListArgs{Station: station}, overviewLimit)
	if err != nil {
		return tui.StationStacks{}, err
	}
	out := tui.StationStacks{NotChecked: g.notChecked}
	for _, r := range g.ok {
		e := tui.StationEngine{Engine: r.target.id(), Grants: r.value.Grants, Problem: r.value.Problem}
		log, err := b.channel(r.target).DeployLog(ctx, control.HostLogListArgs{Limit: control.HostLogMaxLimit})
		if err != nil {
			e.LogProblem = briefReason(err)
		}
		e.Runs = tui.StationRuns(log.Entries, station)
		out.Engines = append(out.Engines, e)
	}
	return out, nil
}
