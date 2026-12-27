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

// marks are the status marks of the header: the running work and the states of Deployment a person
// reacts to, which go with the area when it is hidden.
func (m *Model) marks() []kittui.StatusMark {
	t := m.text
	marks := m.workMarks()
	if mark, ok := m.msgs.Inbox.Mark(t); ok {
		marks = append(marks, mark)
	}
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
			Short: []string{t.Lookup(textHeaderMaintenanceS)}, Rank: kittui.MarkBeforeNormal, Action: actMarkWindow})
	}
	return marks
}

// markClick opens the page of a state of the header; false for any other action.
func (m *Model) markClick(id kittui.ActionID) (cmd tea.Cmd, ok bool) {
	switch id {
	case actSelfUpdate:
		return m.beginSelfUpdate(), true // also while a field takes text
	case kittui.ActionInbox:
		m.openMessages()
		return nil, true
	case actMarkPoll:
		return m.openTab(areaDeployment, kittui.TabID(areaStacks)), true
	case actMarkChanges:
		m.chg.toList()
		return m.openTab(areaDeployment, kittui.TabID(areaChanges)), true
	case actMarkWindow:
		return m.openTab(areaDeployment, kittui.TabID(pageWindow)), true
	}
	return nil, false
}
