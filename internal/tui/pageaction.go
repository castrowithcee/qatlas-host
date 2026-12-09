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
		if id == actAdd {
			return m.adoptAction()
		}
	case areaStacks:
		return m.stacksAction(id)
	case areaSoftware:
		if m.sw.page == swRoutes {
			return m.routeAction(id)
		}
		return m.softwareAction(id)
	case areaSecurity:
		if run := m.securityAction(id); run != nil {
			return run(), true
		}
	case areaBackups:
		return m.backupsAction(id)
	}
	return nil, false
}
