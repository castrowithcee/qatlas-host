package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The clicks on the states of the header. They have no key: each opens the page where the state is shown and dealt with.
const (
	actMarkPoll    kittui.ActionID = "mark.poll"
	actMarkChanges kittui.ActionID = "mark.changes"
	actMarkWindow  kittui.ActionID = "mark.window"
)

// marks are the status marks of the header: the running work, the release and the states of Deployment a person
// reacts to, which go with the area when it is hidden.
func (m *Model) marks() []kittui.StatusMark {
	t := m.text
	marks := append(m.workMarks(), m.releaseMarks()...)
	if !m.loaded || !m.deployShown() {
		return marks
	}
	if m.snap.status.Engine.PollError != "" {
		marks = append(marks, kittui.StatusMark{Kind: kittui.StatusWarn, Text: t.Lookup(textHeaderPollFailed),
			Short: []string{t.Lookup(textHeaderPollFailedS)}, Action: actMarkPoll})
	}
	marks = append(marks, m.uncommittedMarks()...)
	// A closed window is no news; only the running maintenance is shown.
	if w := m.snap.status.Window; w != nil && w.Open {
		marks = append(marks, kittui.StatusMark{Kind: kittui.StatusWarn, Text: t.Lookup(textHeaderMaintenance),
			Short: []string{t.Lookup(textHeaderMaintenanceS)}, Rank: kittui.MarkBeforeBack, Action: actMarkWindow})
	}
	return marks
}

// markClick opens the page of a state of the header; false for any other action.
func (m *Model) markClick(id kittui.ActionID) (cmd tea.Cmd, ok bool) {
	switch id {
	case actMarkPoll:
		return m.openTab(areaDeployment, kittui.TabID(areaStacks)), true
	case actMarkChanges:
		// Several folders with changes have no view of their own: the list names them.
		f, one := m.changedFolderOf("", "")
		if !one {
			return m.openTab(areaDeployment, kittui.TabID(areaStacks)), true
		}
		return m.leaveForm(func() tea.Cmd { return m.showChangesOf(f, "") }), true
	case actMarkWindow:
		return m.openTab(areaDeployment, kittui.TabID(pageWindow)), true
	}
	return nil, false
}
