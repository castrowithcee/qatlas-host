package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// paste gives a paste of the terminal to whatever takes text on the screen, the uppermost first.
func (m *Model) paste(msg tea.PasteMsg) tea.Cmd {
	if cmd, taken := m.paneInput(msg); taken {
		return cmd
	}
	switch text := msg.Content; {
	case m.cmdline != nil:
		m.cmdline.Paste(text)
	case m.helpOpen:
		m.helpPart().Paste(text)
	case m.msgs.window != nil:
	case m.doctorShown():
		m.dv.view.Paste(text)
	case m.modal != nil:
		if m.modal.dialog != nil {
			m.modal.dialog.Paste(text)
		}
	case m.set.form != nil:
		if target := m.set.form.pasteTo(); target != nil {
			target.Paste(text)
		}
	default:
		return m.pastePart(text)
	}
	return nil
}

// pastePart gives a paste to the search of the part of the page that takes text.
func (m *Model) pastePart(text string) tea.Cmd {
	for _, p := range m.parts {
		switch {
		case p.list != nil && p.list.Input() == kittui.InputText:
			p.list.Paste(text)
		case p.log != nil:
			p.log.Paste(text)
		case p.text != nil:
			p.text.Paste(text)
		case p.files != nil && p.files.browser.Paste(text):
			if search, ok := p.files.browser.TakeSearch(); ok {
				return m.fileResult(p.files, kittui.FileResult{Search: &search})
			}
		}
	}
	return nil
}
