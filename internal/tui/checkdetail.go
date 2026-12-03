package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// checkAllKeys is the key of the check of all stacks. Every letter is taken by the kit or by another action, so it
// is the dollar sign, a plain shifted key on common layouts.
func checkAllKeys() []kittui.Action {
	return []kittui.Action{act(actCheckAll, kittui.LevelLetter, textKeyCheckAll, "$")}
}

// stackKeyActs reports whether the key of a stack action acts: in the list of the Stacks area, or the check in the
// open stack detail.
func (m *Model) stackKeyActs(id kittui.ActionID) bool {
	return m.stackRowsShown() || m.detailCheckKey(id)
}

// detailCheckKey reports whether the key is the check of the registries on the overview of the stack detail,
// which asks about the stack shown there.
func (m *Model) detailCheckKey(id kittui.ActionID) bool {
	if m.area != areaDetail || id != actCheck || m.pick != nil || m.formTab() {
		return false
	}
	_, ok := m.rows[m.chosen]
	return ok
}
