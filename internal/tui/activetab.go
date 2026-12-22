package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// activeTab is the sub-tab of the area shown.
func (m *Model) activeTab() kittui.TabID {
	switch m.area {
	case areaSystem:
		return kittui.TabID(m.sys.page)
	case areaDetail:
		return kittui.TabID(areaStacks)
	case areaSettings:
		return kittui.TabID(m.set.page)
	case areaSecurity:
		return kittui.TabID(m.sec.page)
	case areaBackups:
		return kittui.TabID(m.bk.page)
	case areaOverview:
		return kittui.TabID(areaOverview)
	case areaInbox:
		return kittui.TabID(areaProposals)
	}
	return m.screenTab()
}
