package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// detailBarOrder is the order of the bar of the stack detail, the most important action first.
var detailBarOrder = []kittui.ActionID{actContainerLogs, actUpdate, actMajor, actEdit, actBackup, actCheck, actRollback, actDataDirs}

// detailBarActions are the actions of the footer of the detail that stand in the bar, and only those that
// can act on the stack now.
func (m *Model) detailBarActions() []kittui.BarAction {
	hints := m.detailHints()
	var out []kittui.BarAction
	for _, id := range detailBarOrder {
		if i := slices.IndexFunc(hints, func(h kittui.Hint) bool { return h.Action == id }); i >= 0 {
			out = append(out, kittui.BarAction{Action: id, Label: hints[i].Label})
		}
	}
	return out
}

// stackAction runs an action on stacks where the shown screen offers it: on the rows of the Stacks area, as the
// update of the stack the detail shows, or on a container; false where none does.
func (m *Model) stackAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch {
	case m.stackKeyActs(id):
		return m.beginAction(actionKinds[id]), true
	case m.area == areaDetail && id == actUpdate && m.pick == nil:
		if r, ok := m.rows[m.chosen]; ok && r.avail == availUpdate {
			return m.beginAction(kindUpdate), true
		}
		return nil, true
	}
	return m.containerAction(id)
}
