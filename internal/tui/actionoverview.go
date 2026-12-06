package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// helpPart is what the open help or action overview offers the screen.
type helpPart interface {
	kittui.Modal
	Input() kittui.InputFocus
}

// helpPart is the open one of the help and the action overview.
func (m *Model) helpPart() helpPart {
	if m.actionOv != nil {
		return m.actionOv
	}
	return m.help
}

func (m *Model) openActionOverview() {
	keys := m.pageKeys()
	spec := kittui.ActionOverviewSpec{
		Keys: kittui.ActionOverviewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Enter: actEnter, Search: actSearch, Back: actBack, Overview: kittui.ActionActions},
		CloseOutside: true}
	spec.Screen, spec.Everywhere = m.overviewLists(keys)
	o, err := kittui.NewActionOverview(spec, keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.actionOv, m.helpOpen = o, true
}

// helpAnswer runs what the open help or action overview answered. The line of the help to the action overview yields
// its action, which opens the overview. A row of the overview runs as its key does on the screen: msg is the key
// press that chose it, nil for a click. The row of the area choice stands for every digit, so only a digit runs it.
func (m *Model) helpAnswer(act kittui.ActionID, msg *tea.KeyPressMsg) tea.Cmd {
	if act == "" {
		return nil
	}
	overview := m.actionOv != nil
	if overview && act == actArea && (msg == nil || !m.pageKeys().Is(*msg, act, m.input())) {
		return nil
	}
	m.helpOpen, m.actionOv = false, nil
	switch {
	case !overview && act == kittui.ActionActions:
		m.openActionOverview()
	case overview && act != actBack && act != kittui.ActionActions:
		if msg != nil && m.pageKeys().Is(*msg, act, kittui.InputNavigation) {
			return m.press(*msg)
		}
		return m.actionClick(act)
	}
	return nil
}
