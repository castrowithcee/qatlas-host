package tui

import tea "charm.land/bubbletea/v2"

// leaveForm runs leave at once, or, while the open form holds unsaved changes, after the question about
// discarding them; the General form then starts again from the saved values and any other form is closed.
func (m *Model) leaveForm(leave func() tea.Cmd) tea.Cmd {
	f := m.set.form
	if f == nil || !f.form.Changed() {
		return leave()
	}
	m.ask(textTitleDiscard, m.text.Lookup(textAskDiscard), m.text.Lookup(textWhatDiscard), nil, true, func() tea.Cmd {
		if m.set.form == f {
			if f.kind == formGeneral {
				m.set.form = m.generalForm()
			} else {
				m.dropForm()
			}
		}
		return leave()
	})
	return nil
}
