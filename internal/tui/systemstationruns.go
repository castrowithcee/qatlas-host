package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

// The runs of a station are the entries of the action log that name it and a change of the host: only an order the
// station runner carried out leaves such an entry. A proposal an administrator approved is recorded for that
// administrator and names no station, so it never stands here.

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

func (m *Model) stationRunLines(v *stationView, width int) []string {
	t := m.text
	out := []string{m.line(detailMargin, kittui.StyleText, t.Lookup(textRunsTitle), width)}
	switch {
	case v.runsErr != nil:
		return append(out, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textRunsUnreadable, v.runsErr.Error()), width)...)
	case len(v.runs) == 0:
		return append(out, m.line(detailIndent, kittui.StyleHint, t.Lookup(textRunsNone), width))
	}
	for _, e := range v.runs {
		action := t.Lookup(textNoValue)
		if e.Change != nil {
			action = e.Change.ActionID
		}
		result, style := textRunDone, kittui.StyleText
		switch {
		case e.Result == auditlog.ResultSuccess:
		case e.ErrorCode == codeRestored:
			result, style = textRunRestored, kittui.StyleWarn
		case e.ErrorCode == codeUnclear:
			result, style = textRunUnclear, kittui.StyleWarn
		default:
			result, style = textRunFailed, kittui.StyleWarn
		}
		out = append(out, m.line(detailIndent, style, e.Time.In(m.loc).Format("2006-01-02 15:04")+"  "+action+"  "+t.Lookup(result), width))
	}
	return out
}
