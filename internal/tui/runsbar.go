package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// runsBarActions are the actions of the Runs list or its open log that stand in the bar, in the order of their
// weight; the footer leaves them out. They are those the footer hints, so only what works on the marked row.
func (m *Model) runsBarActions() []kittui.BarAction {
	if m.log.open {
		if m.log.view.Searching() || m.log.view.FilterOpen() {
			return nil
		}
		return []kittui.BarAction{{Action: actSaveLog, Label: textKeySaveLog}}
	}
	if m.runsList.Searching() {
		return nil
	}
	var out []kittui.BarAction
	if r, ok := m.selectedRun(); ok && returnable(r) {
		out = append(out, kittui.BarAction{Action: actRollback, Label: textKeyRollback})
	}
	out = append(out, m.cancelBarActions()...)
	h := m.stackOnlyHint()
	return append(out, kittui.BarAction{Action: actServiceLog, Label: textKeySvcLog}, kittui.BarAction{Action: actStackOnly, Label: h.Label})
}
