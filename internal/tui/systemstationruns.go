package tui

import (
	"slices"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

// The runs of a station are the entries of the host log that name it and a change of the host, which only an order the
// station runner carried out leaves, and the orders on stacks of the deploy services (StationRuns). A proposal an
// administrator approved is recorded for that administrator and names no station, so it never stands here.

// maxStationRuns is how many runs the view shows, the newest first.
const maxStationRuns = 8

// codeRestored and codeUnclear are the error codes of the host service for a change that was taken back or broke off.
const (
	codeRestored = "change-restored"
	codeUnclear  = "change-unclear"
)

func directRuns(entries []control.HostLogEntry, station string) []control.HostLogEntry {
	var out []control.HostLogEntry
	for _, e := range entries {
		if e.Action == auditlog.OperationHostChange && e.Station == station && len(out) < maxStationRuns {
			out = append(out, e)
		}
	}
	return out
}

// stationRun is one order of the station that ran, on the host or on a stack.
type stationRun struct {
	at           time.Time
	what         string
	result, code string
}

// stationRunsOf merges the runs on the host and on the stacks, the newest first.
func (m *Model) stationRunsOf(v *stationView) []stationRun {
	var runs []stationRun
	for _, e := range v.runs {
		what := m.text.Lookup(textNoValue)
		if e.Change != nil {
			what = e.Change.ActionID
		}
		runs = append(runs, stationRun{e.Time, what, e.Result, e.ErrorCode})
	}
	many := len(v.grants.Engines) > 1
	for _, eng := range v.grants.Engines {
		for _, e := range eng.Runs {
			what := m.grantActionText(e.Action) + ": " + kittui.Escape(e.Stack)
			if many {
				what += " (" + kittui.Escape(eng.Engine) + ")"
			}
			runs = append(runs, stationRun{e.Time, what, e.Result, e.ErrorCode})
		}
	}
	slices.SortStableFunc(runs, func(a, b stationRun) int { return b.at.Compare(a.at) })
	return runs[:min(len(runs), maxStationRuns)]
}

func (m *Model) stationRunLines(v *stationView, width int) []string {
	t := m.text
	out := []string{m.line(detailMargin, kittui.StyleText, t.Lookup(textRunsTitle), width)}
	if v.runsErr != nil {
		out = append(out, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textRunsUnreadable, v.runsErr.Error()), width)...)
	}
	runs := m.stationRunsOf(v)
	if len(runs) == 0 && v.runsErr == nil {
		return append(out, m.line(detailIndent, kittui.StyleHint, t.Lookup(textRunsNone), width))
	}
	for _, r := range runs {
		result, style := textRunDone, kittui.StyleText
		switch {
		case r.result == auditlog.ResultSuccess:
		case r.code == codeRestored:
			result, style = textRunRestored, kittui.StyleWarn
		case r.code == codeUnclear || r.code == control.CodeOrderUnclear:
			result, style = textRunUnclear, kittui.StyleWarn
		default:
			result, style = textRunFailed, kittui.StyleWarn
		}
		out = append(out, m.wrapped(detailIndent, style, r.at.In(m.loc).Format("2006-01-02 15:04")+"  "+r.what+"  "+t.Lookup(result), width)...)
	}
	return out
}
