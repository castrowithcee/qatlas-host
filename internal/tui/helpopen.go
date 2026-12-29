package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (m *Model) openHelp() {
	help, err := m.newHelp()
	if err != nil {
		m.fail(err.Error())
		return
	}
	m.help, m.helpOpen = help, true
}

// newHelp is the help on the page of the screen shown.
func (m *Model) newHelp() (*kittui.Help, error) {
	help, err := kittui.NewHelp(kittui.HelpSpec{Pages: helpPages, Lang: m.lang, Keys: helpKeys(), CloseOutside: true}, m.keys, m.text)
	if err == nil {
		help.OpenScreen(m.helpScreens()...)
	}
	return help, err
}

// helpKey routes the keys while the help is open and opens it on f9. f9 comes before the dialog and the form,
// which do not handle it, so the help opens over them and closing it returns to them with their input.
func (m *Model) helpKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.helpOpen {
		if act, handled := m.helpPart().Update(msg); handled {
			return m.helpAnswer(act, &msg), true
		}
		if id, ok := m.pageKeys().Match(msg, m.helpPart().Input()); ok && (id == actQuit || id == actForceQuit) {
			return m.quit(), true
		}
		return nil, true
	}
	return nil, m.openByKey(msg)
}

// openByKey opens the help or the action overview for the key of its way in, and reports whether it did.
func (m *Model) openByKey(msg tea.KeyPressMsg) bool {
	id, ok := m.pageKeys().Match(msg, kittui.InputNavigation)
	// The dialog, the form and the messages do not handle the question mark, so it is taken here where it types nothing.
	byMark := id == actHelp && m.helpFocus() != kittui.InputText && (m.modal != nil || m.formFocused() || m.msgs.window != nil)
	switch {
	case ok && (id == actHelpF9 || byMark):
		m.openHelp()
	// k is reserved for the action overview, so no other binding of it exists; f4 and ctrl+space reach it from a text field too.
	case ok && (id == kittui.ActionActionsF4 || id == kittui.ActionActionsCtrlSpace || id == kittui.ActionActions && m.helpFocus() != kittui.InputText):
		m.openActionOverview()
	default:
		return false
	}
	return true
}

// helpFocus is what a key press does right now, where a dialog with an input counts as text.
func (m *Model) helpFocus() kittui.InputFocus {
	if m.modal != nil && m.modal.dialog != nil {
		return m.modal.dialog.Input()
	}
	return m.input()
}

// helpHint names the way to the help: f9 where the question mark types a character, else the question mark.
func (m *Model) helpHint() kittui.Hint {
	act := actHelp
	if m.helpFocus() == kittui.InputText {
		act = actHelpF9
	}
	return kittui.Hint{Action: act, Label: kittui.TextKeyHelp, Kind: kittui.HintAlways}
}

// helpScreen are the keys the help lists for the screen it was opened from.
func (m *Model) helpScreen() []kittui.Hint {
	hints := m.footerHints()
	if !m.onSidebar() && m.zones()[0] != kittui.ZoneForm {
		hints = append(hints, kittui.Hint{Action: actNext, Label: textKeyZone, Priority: 3})
	}
	hints = m.withMoreStackActions(hints)
	// The host key of a remote folder is named by the help only, so the key line keeps its room for navigation.
	if f, ok := m.selectedFolder(); ok && m.stackRowsShown() && !m.set.keyOpen && m.modal == nil && f.Kind == control.SourceKindRemote {
		hints = append(hints, kittui.Hint{Action: actRekey, Label: textKeyRekey})
	}
	return hints
}

// withMoreStackActions adds the stack actions that act on the list, which an open form covers.
func (m *Model) withMoreStackActions(hints []kittui.Hint) []kittui.Hint {
	if !m.stackRowsShown() || m.set.form != nil || len(m.rows) == 0 {
		return hints
	}
	_, onFolder := m.selectedFolder()
	for _, h := range m.moreActionHints() {
		// Without ticked stacks only the check of all acts on a folder row: the other actions need a stack.
		if onFolder && len(m.tickedStacks()) == 0 && h.Action != actCheckAll {
			continue
		}
		if !slices.ContainsFunc(hints, func(have kittui.Hint) bool { return have.Action == h.Action }) {
			hints = append(hints, h)
		}
	}
	return hints
}
