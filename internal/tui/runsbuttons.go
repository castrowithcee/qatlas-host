package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// runsButtons are the actions of the Runs list or its open log that stand in the bar, in the order of their
// weight; the footer leaves them out. They are those the footer hints, so only what works on the marked row.
func (m *Model) runsButtons() []kittui.Hint {
	if m.log.open {
		if m.log.view.Searching() || m.log.view.FilterOpen() {
			return nil
		}
		return []kittui.Hint{{Action: actSaveLog, Label: textKeySaveLog}}
	}
	if m.runsList.Searching() {
		return nil
	}
	var out []kittui.Hint
	if r, ok := m.selectedRun(); ok && returnable(r) {
		out = append(out, kittui.Hint{Action: actRollback, Label: textKeyRollback})
	}
	out = append(out, m.cancelHints()...)
	h := m.stackOnlyHint()
	return append(out, kittui.Hint{Action: actServiceLog, Label: textKeySvcLog}, kittui.Hint{Action: actStackOnly, Label: h.Label})
}
