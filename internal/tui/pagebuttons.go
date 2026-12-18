package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// pageButtons are the actions of the shown screen for the action bar of the frame. An area whose screen has
// actions of its own adds them here; the footer leaves out the hints of the actions that stand in the bar.
func (m *Model) pageButtons() []kittui.Hint {
	if m.doctorShown() {
		return barHints(m.dv.view.BarActions())
	}
	if b := m.shownBrowser(); b != nil {
		return barHints(b.BarActions())
	}
	// The form of a tab page is the page itself and keeps the bar of its tab.
	tabPage := m.area == areaSettings && m.formShown() && m.set.form.tabPage()
	if m.clogShown() || (m.formShown() && !tabPage) || (m.modal != nil && m.modal.sheet()) {
		return nil
	}
	if m.area == areaControl {
		return m.controlHints()
	}
	return m.areaButtons()
}

// areaButtons are the actions of the area's own screen, once no page covers it.
func (m *Model) areaButtons() []kittui.Hint {
	switch {
	case m.stacksButtonsShown():
		return m.stacksButtons()
	case m.area == areaDetail && m.pick == nil:
		if _, ok := m.rows[m.chosen]; ok {
			return m.detailButtons()
		}
	case m.area == areaContainers:
		return m.containerButtons()
	case m.area == areaRuns:
		return m.runsButtons()
	case m.area == areaProposals && m.pv.open:
		return m.proposalButtons()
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
	if key, ok := m.keyOf(id); ok {
		return m.press(key)
	}
	return nil
}

// browserClick runs a click on a button of the action bar through the file browser that offers the action, as its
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
	m.setZone(kittui.ZoneRows)
	return m.fileResult(v, r), true
}

func barHints(bar []kittui.BarAction) []kittui.Hint {
	var out []kittui.Hint
	for _, a := range bar {
		out = append(out, kittui.Hint{Action: a.Action, Label: a.Label, Button: a.Kind})
	}
	return out
}

func barActions(hints []kittui.Hint) []kittui.BarAction {
	var out []kittui.BarAction
	for _, h := range hints {
		out = append(out, kittui.BarAction{Action: h.Action, Label: h.Label, Kind: h.Button})
	}
	return out
}
