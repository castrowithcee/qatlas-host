package tui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// detailBarOrder is the order of the bar of the stack detail, the most important action first.
var detailBarOrder = []kittui.ActionID{actContainerLogs, actUpdate, actCheck, actEdit, actBackup, actRollback, actDataDirs}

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
