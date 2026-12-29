package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The window of the settings and a form over it take their input through the window stack, which also opens their help, their
// action overview and the question about unsaved changes.

// paneParts are the window of the settings and the form over it, none while a sheet fills the workspace.
func (m *Model) paneParts() []any {
	p := &m.set.pane
	switch {
	case !p.open || m.modal != nil && m.modal.sheet():
		return nil
	case m.set.form != nil:
		return []any{p.view, m.set.form.form}
	}
	return []any{p.view}
}

// paneOnTop reports whether the window or its form is the uppermost part of the screen.
func (m *Model) paneOnTop() bool {
	return m.set.pane.open && m.modal == nil && !m.helpOpen && m.msgs.window == nil && m.cmdline == nil && m.win.menu == nil && !m.navOpen()
}

// paneCovered reports whether the stack has a window of its own over the settings.
func (m *Model) paneCovered() bool {
	top := m.paneTop()
	return top != nil && m.set.form == nil && top != any(m.set.pane.view)
}

// paneTop is what has the input while the window is on top: the settings, their form or what the stack opened over them,
// else nil.
func (m *Model) paneTop() any {
	if !m.paneOnTop() {
		return nil
	}
	stack, _, err := m.windowStack()
	if err != nil {
		return nil
	}
	return stack.Top()
}

// paneInput gives a key, a paste or the mouse to the window; taken is false while it is not on top.
func (m *Model) paneInput(msg tea.Msg) (cmd tea.Cmd, taken bool) {
	if !m.paneOnTop() {
		return nil, false
	}
	if m.set.form != nil && m.formBlocked() {
		if key, ok := msg.(tea.KeyPressMsg); ok && m.keys.Is(key, actForceQuit, kittui.InputNavigation) {
			return m.quit(), true
		}
		return nil, true
	}
	stack, _, err := m.windowStack()
	if err != nil {
		return nil, false
	}
	cmd, _ = stack.Update(msg, m.mouseMap)
	return cmd, true
}

// paneFocus is the input focus of the window while it is on top.
func (m *Model) paneFocus() (kittui.InputFocus, bool) {
	if !m.paneOnTop() {
		return kittui.InputNavigation, false
	}
	if top, ok := m.paneTop().(interface{ Input() kittui.InputFocus }); ok {
		return top.Input(), true
	}
	return kittui.InputNavigation, true
}

// paneFormAnswer runs what the form over the window reported.
func (m *Model) paneFormAnswer(act kittui.ActionID) (cmd tea.Cmd, done bool) {
	if act == actEnter && m.openEditor(m.set.form) {
		return nil, false
	}
	cmd, _ = m.formAct(act, true)
	return cmd, false
}

// paneScreens are the screen IDs of the window for the help, the most specific first.
func (m *Model) paneScreens() []string {
	var ids []string
	if m.set.form != nil {
		ids = append(ids, titleScreen(m.set.form.title))
	}
	section := string(m.set.pane.view.Section())
	if section == string(uiprefs.SectionLook) || section == string(uiprefs.SectionGeneral) {
		section = "general"
	}
	return append(ids, string(areaPlatform)+"/"+section, string(areaPlatform))
}

// paneHelp is the help over the window.
func (m *Model) paneHelp(...string) *kittui.Help {
	help, err := m.newHelp()
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	return help
}

// paneStack is the part of the spec of the window stack for the settings on top.
func (m *Model) paneStack(spec *kittui.WindowStackSpec) {
	spec.Help, spec.NewHelp = actHelp, m.paneHelp
	spec.Overview, spec.OverviewCloseOutside = tuiparts.OverviewKeys(), true
}
