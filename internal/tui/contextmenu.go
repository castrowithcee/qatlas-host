package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// menuLeftOut are actions of a screen that act on a list as a whole or on the focus, not on an entry.
var menuLeftOut = append([]kittui.ActionID{actSearch, actNext, actPrev}, stacksListActions...)

// menuActions are what can be done with the marked entry now: the rows of "This screen" of the action overview,
// so a menu names nothing the action overview does not.
func (m *Model) menuActions() []kittui.Hint {
	if m.modal != nil {
		return nil
	}
	keys := m.pageKeys()
	rows, _ := m.overviewLists(keys)
	hints, _, _ := m.screenHints()
	var out []kittui.Hint
	for _, r := range rows {
		if slices.Contains(menuLeftOut, r.Action) {
			continue
		}
		if label := menuLabel(keys, hints, r.Action); label != "" {
			out = append(out, kittui.Hint{Action: r.Action, Label: label})
		}
	}
	return out
}

func menuKeys() kittui.ContextMenuKeys {
	return kittui.ContextMenuKeys{Up: actUp, Down: actDown, Enter: actEnter, Back: actBack}
}

// menuLabel is the name of id as the screen hints it, else as the key table names it.
func menuLabel(keys *kittui.Keymap, hints []kittui.Hint, id kittui.ActionID) kittui.TextID {
	actions := keys.Actions()
	first := func(way kittui.ActionID) kittui.ActionID {
		if i := slices.IndexFunc(actions, func(a kittui.Action) bool { return a.ID == way }); i >= 0 && actions[i].SecondWayOf != "" {
			return actions[i].SecondWayOf
		}
		return way
	}
	for _, h := range hints {
		if first(h.Action) == id && h.Label != "" {
			return h.Label
		}
	}
	if i := slices.IndexFunc(actions, func(a kittui.Action) bool { return a.ID == id }); i >= 0 {
		return actions[i].Help
	}
	return ""
}

// menuMarker marks the entry r asks the menu of, in the list or file browser drawn under the pointer. It reports
// whether the entry is still there; nil where nothing under the pointer has a menu.
func (m *Model) menuMarker(r kittui.MouseResult) func() bool {
	p, ok := m.partAt(r.X, r.Y)
	switch {
	case !ok:
		return nil
	case p.files != nil && p.files.browser != nil:
		b := p.files.browser
		return func() bool {
			_, ok := b.MenuEntry(r)
			if ok {
				m.setZone(kittui.ZoneRows)
			}
			return ok
		}
	case p.list != nil:
		return func() bool {
			m.activateList(p.list)
			_, ok := p.list.MenuEntry(r)
			if ok && slices.Contains(m.zones(), kittui.ZoneRows) {
				m.setZone(kittui.ZoneRows)
			}
			return ok
		}
	}
	return nil
}

// openContextMenu marks the entry under the pointer and opens its menu; an entry without an action opens none.
func (m *Model) openContextMenu(r kittui.MouseResult) tea.Cmd {
	if m.modal != nil || m.helpOpen || m.navOpen() || m.sidebarOpen() {
		return nil
	}
	mark := m.menuMarker(r)
	if mark == nil || !mark() {
		return nil
	}
	spec := kittui.ContextMenuSpec{X: r.X, Y: r.Y, Keys: menuKeys(),
		Actions: m.menuActions(), Acts: func(id kittui.ActionID) bool {
			return mark() && slices.ContainsFunc(m.menuActions(), func(h kittui.Hint) bool { return h.Action == id })
		}}
	menu, err := kittui.NewContextMenu(spec, m.pageKeys(), m.text)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	if len(menu.Actions()) > 0 {
		m.win.menu = menu
	}
	return nil
}

// menuKey gives a key to the open context menu; a key it does not read does nothing.
func (m *Model) menuKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.win.menu == nil {
		return nil, false
	}
	// A question that came up meanwhile owns the keys.
	if m.modal != nil {
		m.win.menu = nil
		return nil, false
	}
	if m.keys.Is(msg, actForceQuit, kittui.InputNavigation) {
		return m.quit(), true
	}
	act, _ := m.win.menu.Update(msg)
	return m.menuDone(act), true
}

// menuMouse gives the mouse to the open context menu, or opens the one r asks for.
func (m *Model) menuMouse(r kittui.MouseResult) tea.Cmd {
	if m.win.menu == nil {
		return m.openContextMenu(r)
	}
	if r.WheelSteps != 0 {
		m.win.menu.Wheel(r.WheelSteps)
		return nil
	}
	act, _ := m.win.menu.Click(r)
	return m.menuDone(act)
}

// menuDone closes the menu and runs the chosen action the way its button does, so a question comes as with the key.
func (m *Model) menuDone(act kittui.ActionID) tea.Cmd {
	if act == "" {
		return nil
	}
	m.win.menu = nil
	if act == actBack {
		return nil
	}
	return m.actionClick(act)
}
