package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// leaveForm runs leave at once, or, while the open form holds unsaved changes, after the question about
// discarding them; a page form then starts again from the saved values and any other form is closed.
func (m *Model) leaveForm(leave func() tea.Cmd) tea.Cmd {
	f := m.set.form
	if f == nil || !f.form.Changed() {
		return leave()
	}
	m.ask(textTitleDiscard, m.text.Lookup(textAskDiscard), m.text.Lookup(textWhatDiscard), nil, true, func() tea.Cmd {
		if m.set.form == f {
			if f.isPage() {
				m.restartPage(f)
			} else {
				m.dropForm()
				m.showWindowPage()
			}
		}
		return leave()
	})
	return nil
}

// isPage says the form is the whole page of its tab or view, with the focus first outside it.
func (f *settingsForm) isPage() bool {
	return f.kind == formGeneral || f.kind == formKey || f.kind == formWindowHost || f.onDetailTab()
}

// restartPage starts a page form again from the saved state. A page of the detail reads it anew and keeps the
// old form until the read starts, so a question or result still has the page behind it.
func (m *Model) restartPage(f *settingsForm) {
	if f.onDetailTab() {
		m.detail.read = false
		return
	}
	m.set.form = m.pageForm(f.kind)
}

// discardPage starts a page form again after a discard. A page of the detail keeps a form without changes, and
// the question about changes already had it read anew.
func (m *Model) discardPage(f *settingsForm) {
	if !f.onDetailTab() {
		m.set.form = m.pageForm(f.kind)
	}
}

// pageForm is the form of a page, built from the saved state.
func (m *Model) pageForm(kind formKind) *settingsForm {
	switch kind {
	case formKey:
		return m.keyPageForm()
	case formWindowHost:
		return m.windowHostForm()
	}
	return m.generalForm()
}

// pageZones are the focus zones of a page form: the lines above it and the form.
func (f *settingsForm) pageZones() []kittui.FocusZone {
	if f.kind == formKey {
		return []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneForm}
	}
	return []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneSubtabs, kittui.ZoneForm}
}

// afterWrite closes the form a write answered; a page form starts again from the saved state.
func (m *Model) afterWrite() {
	switch f := m.set.form; {
	case f == nil:
	case f.isPage():
		m.restartPage(f)
	default:
		m.set.form = nil
		m.showWindowPage()
	}
}

// tabPage says the form is the whole page of its Settings tab, so it shows no title of its own.
func (f *settingsForm) tabPage() bool { return f.kind == formGeneral || f.kind == formWindowHost }
