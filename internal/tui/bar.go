package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// barActions are the actions of the shown screen for the action bar of the frame. An area whose screen has
// actions of its own adds them here; the footer leaves out the hints of the actions that stand in the bar.
func (m *Model) barActions() []kittui.BarAction {
	if m.doctorShown() {
		return m.dv.view.BarActions()
	}
	if b := m.shownBrowser(); b != nil {
		return b.BarActions()
	}
	// The form of a tab page is the page itself and keeps the bar of its tab.
	tabPage := m.area == areaSettings && m.formShown() && m.set.form.tabPage()
	if m.clogShown() || (m.formShown() && !tabPage) || (m.modal != nil && m.modal.sheet()) {
		return nil
	}
	if m.area == areaControl {
		return m.controlBarActions()
	}
	return m.areaBarActions()
}

// areaBarActions are the actions of the area's own screen, once no page covers it.
func (m *Model) areaBarActions() []kittui.BarAction {
	switch {
	case m.stacksBarShown():
		return m.stacksBarActions()
	case m.area == areaDetail && m.pick == nil:
		if _, ok := m.rows[m.chosen]; ok {
			return m.detailBarActions()
		}
	case m.area == areaContainers:
		return m.containerBarActions()
	case m.area == areaRuns:
		return m.runsBarActions()
	case m.area == areaProposals && m.pv.open:
		return m.proposalBarActions()
	case m.area == areaSettings:
		return m.settingsBarActions()
	case m.area == areaSystem:
		return m.systemBarActions()
	case m.area == areaSecurity:
		return m.securityBarActions()
	case m.area == areaBackups:
		return m.backupsBarActions()
	case m.area == areaSoftware, m.area == areaNetwork, m.area == areaChanges:
		return m.ownAreaBar()
	}
	return nil
}

// ownAreaBar are the actions of Software, Network and Changes, whose hints name them.
func (m *Model) ownAreaBar() []kittui.BarAction {
	switch m.area {
	case areaSoftware:
		return m.softwareBarActions()
	case areaChanges:
		return m.changesPageBar()
	}
	return m.networkBarActions()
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
	if cmd, ok := m.barClick(id); ok {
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

// barClick runs a click on a button of the action bar through the file browser that offers the action, as its
// key does; false where no shown browser offers it.
func (m *Model) barClick(id kittui.ActionID) (tea.Cmd, bool) {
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
