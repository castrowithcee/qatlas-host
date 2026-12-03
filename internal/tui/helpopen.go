package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func (m *Model) openHelp() {
	help, err := kittui.NewHelp(kittui.HelpSpec{Pages: helpPages, Lang: m.lang, Screen: m.helpScreen(),
		Global: []kittui.ActionID{actHelp, actArea, actReload, actBack, actQuit}, Keys: helpKeys(), CloseOutside: true}, m.keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	help.OpenScreen(m.helpScreens()...)
	m.help, m.helpOpen = help, true
}

// helpKey routes the keys while the help is open and opens it on f9. f9 comes before the dialog and the form,
// which do not handle it, so the help opens over them and closing it returns to them with their input.
func (m *Model) helpKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.helpOpen {
		if act, handled := m.help.Update(msg); handled {
			if act != "" {
				m.helpOpen = false
			}
			return nil, true
		}
		if id, ok := m.keys.Match(msg, kittui.InputNavigation); ok && (id == actQuit || id == actForceQuit) {
			return m.quit(), true
		}
		return nil, true
	}
	id, ok := m.keys.Match(msg, kittui.InputNavigation)
	// The dialog and the form do not handle the question mark, so it is taken here where it types nothing.
	byMark := id == actHelp && m.helpFocus() != kittui.InputText && (m.modal != nil || m.formFocused())
	if ok && (id == actHelpF9 || byMark) {
		m.openHelp()
		return nil, true
	}
	return nil, false
}

// helpFocus is what a key press does right now, where a dialog with an input counts as text.
func (m *Model) helpFocus() kittui.InputFocus {
	if m.modal != nil && m.modal.dialog != nil {
		return m.modal.dialog.Input()
	}
	return m.input()
}

// headerKeys names the way to the help: f9 where the question mark types a character, else the question mark.
func (m *Model) headerKeys() []kittui.Hint {
	act := actHelp
	if m.helpFocus() == kittui.InputText {
		act = actHelpF9
	}
	return []kittui.Hint{{Action: act, Label: kittui.TextKeyHelp}}
}

// helpScreen are the keys the help lists for the screen it was opened from.
func (m *Model) helpScreen() []kittui.Hint {
	hints := m.footer()
	if m.focus() != kittui.ZoneTabs && m.zones()[0] != kittui.ZoneForm {
		hints = append(hints, kittui.Hint{Action: actNext, Label: textKeyZone, Priority: 3})
	}
	if m.stackRowsShown() && len(m.rows) > 0 {
		for _, h := range m.moreActionHints() {
			if !slices.ContainsFunc(hints, func(have kittui.Hint) bool { return have.Action == h.Action }) {
				hints = append(hints, h)
			}
		}
	}
	return hints
}
