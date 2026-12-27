package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// MenuEntry marks the entry of the shown list whose context menu res asks for (MouseResult.Menu). It is false for
// any other result and once the list no longer shows the entry.
func (m *View) MenuEntry(res kittui.MouseResult) bool {
	list := m.list
	switch {
	case m.mv != nil:
		list = m.mv.list
	case m.open:
		return false
	}
	if list == nil {
		return false
	}
	_, ok := list.MenuEntry(res)
	return ok
}
