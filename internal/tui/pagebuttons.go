package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// pageButtons are the main actions of the shown screen, the most important first. An area whose screen has actions
// of its own adds them here. The file browser and the doctor name theirs in their own hints.
func (m *Model) pageButtons() []kittui.Hint {
	// The form of a tab page is the page itself and leaves the buttons of its tab while it has no focus.
	tabPage := m.area == areaSettings && m.formShown() && m.set.form.tabPage()
	switch {
	case m.modal != nil, m.doctorShown(), m.clogShown(), m.formShown() && !tabPage, m.formFocused(),
		m.input() == kittui.InputText, m.shownBrowser() != nil:
		return nil
	case m.area == areaControl:
		return m.ctl.Hints()
	case m.area == areaChanges:
		return m.changesPageHints()
	}
	return m.areaButtons()
}

// footerHints are the hints of the footer: the main actions of the page with the first one as the primary button,
// then the other keys. The main actions stay longer than the rest where the room runs short.
func (m *Model) footerHints() []kittui.Hint {
	buttons := slices.Clone(m.pageButtons())
	for i := range buttons {
		buttons[i].Priority = 1
	}
	if len(buttons) > 0 && buttons[0].Button == kittui.ButtonNormal {
		buttons[0].Button = kittui.ButtonPrimary
	}
	rest := slices.DeleteFunc(slices.Clone(m.footer()), func(h kittui.Hint) bool {
		return slices.ContainsFunc(buttons, func(b kittui.Hint) bool { return b.Action == h.Action })
	})
	return m.withBack(append(buttons, rest...))
}

// withBack keeps the way back in the footer at every width: a hint that already uses its key never gives way, else a
// button stands before the keys every screen has. Behind a question the key belongs to the question, and the list of
// the stacks leads nowhere back.
func (m *Model) withBack(hints []kittui.Hint) []kittui.Hint {
	covered := m.clogShown() || m.doctorShown() || m.pageFormArea() && m.set.form != nil || m.set.keyOpen || m.stackViewShown()
	if m.modal != nil || m.area == areaStacks && !covered || tuiparts.KeepBack(hints) {
		return hints
	}
	at := slices.IndexFunc(hints, func(h kittui.Hint) bool { return h.Action == actMenu || h.Action == actReload })
	if at < 0 {
		at = len(hints)
	}
	return slices.Insert(hints, at, kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Kind: kittui.HintAlways})
}

// areaButtons are the actions of the area's own screen, once no page covers it.
func (m *Model) areaButtons() []kittui.Hint {
	switch {
	case m.area == areaStacks:
		return m.stacksButtons()
	case m.area == areaDetail && m.pick == nil:
		if _, ok := m.rows[m.chosen]; ok {
			return m.detailButtons()
		}
	case m.area == areaContainers:
		return m.containerButtons()
	case m.area == areaRuns:
		return m.runsButtons()
	case m.proposalsPage():
		return m.proposalsPageButtons()
	case m.area == areaSettings:
		return m.settingsButtons()
	case m.area == areaSystem:
		return m.systemButtons()
	case m.area == areaSecurity:
		return m.securityButtons()
	case m.area == areaBackups:
		return m.backupsButtons()
	case m.area == areaSoftware:
		return m.softwareButtons()
	case m.area == areaNetwork:
		return m.networkButtons()
	}
	return nil
}

func pageButton(a kittui.ActionID, label kittui.TextID) kittui.Hint {
	return kittui.Hint{Action: a, Label: label}
}

// dangerButton is the button of an action that destroys.
func dangerButton(a kittui.ActionID, label kittui.TextID) kittui.Hint {
	return kittui.Hint{Action: a, Label: label, Button: kittui.ButtonDanger}
}

// shownFiles is the place whose browser the workspace draws, nil while another page covers it.
func (m *Model) shownFiles() *fileView {
	var v *fileView
	switch {
	case m.modal != nil && m.modal.sheet(), m.clogShown(), m.doctorShown(), m.formShown():
		return nil
	case m.area == areaSystem:
		s := m.sys
		if !s.loaded || s.changes != nil || s.page != pageFolders || s.fold.asked != "" {
			return nil
		}
		v = m.hostFiles()
	case m.area == areaStacks && m.loaded && !m.setupShown():
		v = m.shownStackFiles()
	}
	if v == nil || v.preview != nil {
		return nil
	}
	return v
}

// shownBrowser is the file browser the workspace draws, nil where there is none.
func (m *Model) shownBrowser() *kittui.FileBrowser {
	if v := m.shownFiles(); v != nil {
		return v.browser
	}
	return nil
}

// actionClick is a click on a button or hint that stands for an action: the shown file browser runs its own
// actions, any other takes the way of the key.
func (m *Model) actionClick(id kittui.ActionID) tea.Cmd {
	if cmd, ok := m.browserClick(id); ok {
		return cmd
	}
	if cmd, ok := m.markClick(id); ok {
		return cmd
	}
	if key, ok := m.keyOf(id); ok {
		return m.press(key)
	}
	return nil
}

// browserClick runs a click on a button of the footer through the file browser that offers the action, as its
// key does; false where no shown browser offers it.
func (m *Model) browserClick(id kittui.ActionID) (tea.Cmd, bool) {
	v := m.shownFiles()
	if v == nil || v.browser == nil || !slices.ContainsFunc(v.browser.BarActions(), func(a kittui.BarAction) bool { return a.Action == id }) {
		return nil, false
	}
	r, ok := v.browser.Act(id)
	if !ok {
		return nil, false
	}
	return m.fileResult(v, r), true
}
