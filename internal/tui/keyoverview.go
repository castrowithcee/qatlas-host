package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// helpPart is what the open help or key overview offers the screen.
type helpPart interface {
	kittui.Modal
	Input() kittui.InputFocus
}

// helpPart is the open one of the help and the key overview.
func (m *Model) helpPart() helpPart {
	if m.keyOv != nil {
		return m.keyOv
	}
	return m.help
}

func (m *Model) openKeyOverview() {
	o, err := kittui.NewKeyOverview(kittui.KeyOverviewSpec{
		Keys: kittui.KeyOverviewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Enter: actEnter, Search: actSearch, Back: actBack, Overview: kittui.ActionKeys},
		CloseOutside: true}, m.keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.keyOv, m.helpOpen = o, true
}

// helpAnswer runs what the open help or key overview answered. The line of the help to the key overview yields
// its action, which opens the overview. A row of the overview runs as its key does on the screen: msg is the key
// press that chose it, nil for a click. The row of the area choice stands for every digit, so only a digit runs it.
func (m *Model) helpAnswer(act kittui.ActionID, msg *tea.KeyPressMsg) tea.Cmd {
	if act == "" {
		return nil
	}
	overview := m.keyOv != nil
	if overview && act == actArea && (msg == nil || !m.keys.Is(*msg, act, m.input())) {
		return nil
	}
	m.helpOpen, m.keyOv = false, nil
	switch {
	case !overview && act == kittui.ActionKeys:
		m.openKeyOverview()
	case overview && act != actBack && act != kittui.ActionKeys:
		if msg != nil && m.keys.Is(*msg, act, kittui.InputNavigation) {
			return m.press(*msg)
		}
		return m.actionClick(act)
	}
	return nil
}
