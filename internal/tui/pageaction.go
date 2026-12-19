package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// pageActionOnly is pageAction for a key that does nothing else where the area has no action for it.
func (m *Model) pageActionOnly(id kittui.ActionID) tea.Cmd {
	cmd, _ := m.pageAction(id)
	return cmd
}

// pageAction gives a key of an action of the pages to the area shown; handled is false where the area has none for it.
func (m *Model) pageAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	switch m.area {
	case areaSystem:
		return m.systemAction(id)
	case areaProposals:
		if m.pv.open {
			return m.proposalAction(id)
		}
	case areaSettings:
		return m.settingsAction(id)
	case areaDetail:
		return m.detailAction(id)
	case areaRuns:
		return m.runsAction(id)
	case areaContainers:
		switch id {
		case actAdd:
			return m.adoptAction()
		case actStatsPeriod:
			return m.nextStatsPeriod()
		default:
			return m.adoptMultiAction(id)
		}
	case areaStacks:
		return m.stacksAction(id)
	case areaSoftware:
		return m.softwarePageAction(id)
	case areaSecurity:
		if run := m.securityAction(id); run != nil {
			return run(), true
		}
	case areaBackups, areaNetwork, areaControl, areaChanges:
		return m.ownAreaAction(id)
	}
	return nil, false
}

// ownAreaAction gives a key to the areas that are a screen of their own, Backups, Network and Control, and to Changes.
func (m *Model) ownAreaAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	switch m.area {
	case areaBackups:
		return m.backupsAction(id)
	case areaControl:
		return m.controlAction(id)
	case areaChanges:
		return m.changesPageAction(id)
	}
	return m.networkPageAction(id)
}
