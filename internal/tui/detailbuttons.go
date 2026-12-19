package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// detailButtonOrder is the order of the main actions of the stack detail, the most important action first.
var detailButtonOrder = []kittui.ActionID{actContainerLogs, actUpdate, actMajor, actCancelRun, actRollback, actDataDirs, actOpenPort, actRemoveSettings, actCheck}

// detailButtons are the main actions of the overview of the detail, only those that can act on the stack now. The
// keys that lead to the form pages are none of them.
func (m *Model) detailButtons() []kittui.Hint {
	if m.formTab() {
		return nil
	}
	hints := m.detailHints()
	var out []kittui.Hint
	for _, id := range detailButtonOrder {
		if i := slices.IndexFunc(hints, func(h kittui.Hint) bool { return h.Action == id }); i >= 0 {
			out = append(out, kittui.Hint{Action: id, Label: hints[i].Label})
		}
	}
	return out
}

// stackAction runs an action on stacks where the shown screen offers it: on the rows of the Stacks area, as the
// update of the stack the overview of the detail shows, or on a container; false where none does.
func (m *Model) stackAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch {
	case m.area == areaControl:
		return m.controlAction(id)
	case m.stackKeyActs(id):
		return m.beginAction(actionKinds[id]), true
	case m.area == areaDetail && id == actUpdate && m.pick == nil && !m.formTab():
		if r, ok := m.rows[m.chosen]; ok && r.avail == availUpdate {
			return m.beginAction(kindUpdate), true
		}
		return nil, true
	}
	return m.containerAction(id)
}
