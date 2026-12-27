package tui

import (
	tea "charm.land/bubbletea/v2"
)

// toClipboard hands text to the clipboard of the terminal. A field pastes the text copied last, so the key table keeps it.
func (m *Model) toClipboard(text string) tea.Cmd {
	m.keys.KeepCopy(text)
	return m.copied(text)
}

// fieldCopy hands what a text field copied at the last key to the clipboard.
func (m *Model) fieldCopy() tea.Cmd {
	if text, ok := m.keys.TakeCopy(); ok {
		return m.toClipboard(text)
	}
	return nil
}

// selectMouse reads a mouse event for the text selection first. A press on selectable text is held back, so a
// drag never acts as a click; the release without motion hands the click on, as the press would have. The
// copied text goes to the clipboard through the terminal.
func (m *Model) selectMouse(msg tea.MouseMsg) tea.Cmd {
	if text, copied := m.sel.Mouse(m.mouseMap, msg); copied {
		return m.toClipboard(text)
	}
	if _, ok := msg.(tea.MouseClickMsg); ok && m.sel.Holds() {
		return nil
	}
	if click, ok := m.sel.Replay(); ok {
		msg = click
	}
	return m.navMouse(msg)
}
