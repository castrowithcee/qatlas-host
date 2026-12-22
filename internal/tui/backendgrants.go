package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (b *ChannelBackend) GrantList(ctx context.Context, stack string) (res control.GrantListResult, err error) {
	err = b.call(ctx, control.GrantListCommand, control.GrantListArgs{Stack: stack}, &res)
	return res, err
}

// grantReads are the reads of grants a Backend does.
type grantReads interface {
	// StationStacks reads what every deploy service holds of one control station: its grants and the orders it ran.
	StationStacks(ctx context.Context, station string) (StationStacks, error)
	// GrantList reads the standing grants of one stack; it needs no root for an administrator.
	GrantList(ctx context.Context, stack string) (control.GrantListResult, error)
}

// StationStacks is what the deploy services hold of one control station, by engine, and the engines that could not
// be asked.
type StationStacks struct {
	Engines    []StationEngine
	NotChecked []control.EngineNotChecked
}

// StationEngine is one deploy service: the grants of the station, and its latest entries of orders of the station.
// Problem is set when the grants cannot be read there, LogProblem when the action log cannot.
type StationEngine struct {
	Engine              string
	Grants              []control.GrantInfo
	Runs                []control.DeployLogEntry
	Problem, LogProblem string
}

// StationRuns keeps the entries of the orders of a station that a deploy service carried out or broke off; an order
// it refused is recorded under the command that brought it.
func StationRuns(entries []control.DeployLogEntry, station string) []control.DeployLogEntry {
	var out []control.DeployLogEntry
	for _, e := range entries {
		if e.Station == station && e.Action != "" && e.Class == control.ClassChange.String() && e.Command != control.StationStackOrderCommand {
			out = append(out, e)
		}
	}
	return out
}

func (b *ChannelBackend) StationStacks(ctx context.Context, station string) (StationStacks, error) {
	var res control.GrantListResult
	if err := b.call(ctx, control.GrantListCommand, control.GrantListArgs{Station: station}, &res); err != nil {
		return StationStacks{}, err
	}
	e := StationEngine{Grants: res.Grants, Problem: res.Problem}
	log, err := b.DeployLog(ctx, control.HostLogListArgs{Limit: control.HostLogMaxLimit})
	if err != nil {
		e.LogProblem = err.Error()
	}
	e.Runs = StationRuns(log.Entries, station)
	return StationStacks{Engines: []StationEngine{e}}, nil
}
