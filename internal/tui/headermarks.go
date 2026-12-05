package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// marks are the status marks of the header.
func (m *Model) marks() []kittui.StatusMark {
	t := m.text
	var marks []kittui.StatusMark
	// The refresh comes and goes before the running work, so that mark keeps its place.
	if m.loading {
		marks = append(marks, kittui.StatusMark{Kind: kittui.StatusBusy, Text: t.Lookup(textHeaderRefreshing)})
	}
	marks = append(marks, m.workMarks()...)
	marks = append(marks, m.releaseMarks()...)
	if !m.loaded {
		return marks
	}
	if m.snap.status.Engine.PollError != "" {
		marks = append(marks, kittui.StatusMark{Kind: kittui.StatusWarn, Text: t.Lookup(textHeaderPollFailed),
			Short: []string{t.Lookup(textHeaderPollFailedS)}})
	}
	marks = append(marks, m.uncommittedMarks()...)
	if w := m.snap.status.Window; w != nil {
		// A closed window is no news; only the running maintenance is shown.
		if w.Open {
			marks = append(marks, kittui.StatusMark{Kind: kittui.StatusWarn, Text: t.Lookup(textHeaderMaintenance),
				Short: []string{t.Lookup(textHeaderMaintenanceS)}, Rank: kittui.MarkBeforeBack})
		}
	}
	return marks
}
