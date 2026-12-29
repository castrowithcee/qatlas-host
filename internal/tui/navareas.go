package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
)

// The tab line shows the Overview, one area for each part of qhost that has a page, and the Settings. The screens of
// the interface (Model.area) stand under them as sub-tabs: Stacks, Changes, Runs, Containers, Proposals and the
// Settings pages of the deploy service instances under Deployment, the System pages and the Settings pages of
// hostPages under Host, but those of monitorPages under Monitoring, and the other Settings pages under Settings. The
// Security screen has the sub-tabs SSH and Firewall and the Backups screen the sub-tabs Targets and Regular backup,
// which are their pages, not screens of their own. The Overview, Software, Network and Control are a screen and an area
// alike; the stack detail stands under Deployment > Stacks with its pages as sections, whichever screen it was opened
// from.
const (
	areaHost       kittui.AreaID = "host"
	areaDeployment kittui.AreaID = "deployment"
	areaPlatform   kittui.AreaID = "platform"
)

func areas() []kittui.Area {
	return []kittui.Area{
		{ID: areaOverview, Title: textAreaOverview, Tabs: overviewTabs()},
		{ID: areaHost, Title: textAreaHost, Tabs: hostTabs()},
		{ID: areaSecurity, Title: textAreaSecurity, Tabs: securityTabs()},
		{ID: areaBackups, Title: textAreaBackups, Tabs: backupTabs()},
		{ID: areaMonitoring, Title: textAreaMonitoring, Tabs: systemTabs(true)},
		{ID: areaSoftware, Title: textAreaSoftware, Tabs: softwareTabs()},
		{ID: areaNetwork, Title: textAreaNetwork, Tabs: networkTabs()},
		{ID: areaDeployment, Title: textAreaDeployment, Tabs: deploymentTabs()},
		{ID: areaControl, Title: controlview.TextArea},
		{ID: areaPlatform, Title: textAreaPlatform, Tabs: platformTabs()},
	}
}

// overviewTabs are the sub-tabs of the Overview: the overview itself and the proposals of all services.
func overviewTabs() []kittui.Tab {
	return []kittui.Tab{{ID: kittui.TabID(areaOverview), Title: textAreaOverview}, {ID: kittui.TabID(areaProposals), Title: textAreaProposals}}
}

type deployList struct {
	screen kittui.AreaID
	title  kittui.TextID
}

// deployLists are the screens of Deployment that are sub-tabs of their own; its Settings pages follow them.
var deployLists = []deployList{
	{areaStacks, textAreaStacks}, {areaChanges, textAreaChanges}, {areaRuns, textAreaRuns}, {areaContainers, textAreaContainers}, {areaProposals, textAreaProposals},
}

// deploymentTabs are the sub-tabs of Deployment: its lists, then the settings of the instances as a group.
func deploymentTabs() []kittui.Tab {
	tabs := make([]kittui.Tab, 0, len(deployLists)+len(deployPages))
	for _, l := range deployLists {
		tabs = append(tabs, kittui.Tab{ID: kittui.TabID(l.screen), Title: l.title})
	}
	for _, p := range settingsPages {
		if slices.Contains(deployPages, p.page) {
			tabs = append(tabs, kittui.Tab{ID: kittui.TabID(p.page), Title: p.title, GroupStart: len(tabs) == len(deployLists)})
		}
	}
	return tabs
}

// hostPages are the Settings pages that stand under Host, after its System pages.
var hostPages = []settingsPage{pageProfiles}

func hostTabs() []kittui.Tab {
	tabs := systemTabs(false)
	for _, p := range settingsPages {
		if slices.Contains(hostPages, p.page) {
			tabs = append(tabs, kittui.Tab{ID: kittui.TabID(p.page), Title: p.title})
		}
	}
	return tabs
}

// platformTabs are the sub-tabs of Settings: the Settings pages that belong neither to Deployment nor to Host.
func platformTabs() []kittui.Tab {
	var tabs []kittui.Tab
	for _, p := range settingsPages {
		if !slices.Contains(deployPages, p.page) && !slices.Contains(hostPages, p.page) {
			tabs = append(tabs, kittui.Tab{ID: kittui.TabID(p.page), Title: p.title})
		}
	}
	return tabs
}

// place names a page for a hint, as "Host > Users".
func (m *Model) place(area, page kittui.TextID) string {
	return m.text.Lookup(area) + " > " + m.text.Lookup(page)
}

// areaOf is the area of the tab line the screen stands under.
func (m *Model) areaOf(screen kittui.AreaID) kittui.AreaID {
	switch screen {
	case areaInbox:
		return areaOverview
	case areaOverview, areaSecurity, areaBackups, areaSoftware, areaNetwork, areaControl:
		return screen
	case areaSystem:
		if slices.Contains(monitorPages, m.sys.page) {
			return areaMonitoring
		}
		return areaHost
	case areaSettings:
		if slices.Contains(deployPages, m.set.page) {
			return areaDeployment
		}
		if slices.Contains(hostPages, m.set.page) {
			return areaHost
		}
		return areaPlatform
	}
	return areaDeployment
}

// screenOf is the screen that shows the sub-tab tab of area.
func screenOf(area kittui.AreaID, tab kittui.TabID) kittui.AreaID {
	switch area {
	case areaOverview:
		if tab == kittui.TabID(areaProposals) {
			return areaInbox
		}
	case areaHost, areaMonitoring:
		if slices.Contains(hostPages, settingsPage(tab)) {
			return areaSettings
		}
		return areaSystem
	case areaPlatform:
		return areaSettings
	case areaDeployment:
		if slices.ContainsFunc(deployLists, func(l deployList) bool { return kittui.TabID(l.screen) == tab }) {
			return kittui.AreaID(tab)
		}
		return areaSettings
	}
	return area
}

// readOwnArea reads again what an area that is a screen of its own shows.
func (m *Model) readOwnArea() tea.Cmd {
	switch m.area {
	case areaNetwork:
		if m.ts.nw.page == netAddresses {
			return m.readNetShow()
		}
		return m.readTailscale()
	case areaSecurity:
		return m.readSecurity()
	case areaSoftware:
		if m.sw.page == swRoutes {
			return m.readRoutes()
		}
		return m.readSoftware()
	}
	return m.readBackupsPage()
}

// keepTab notes the sub-tab shown, before the screen changes, so its area opens on it again.
func (m *Model) keepTab() {
	if m.area == areaDetail {
		return
	}
	if m.lastTab == nil {
		m.lastTab = map[kittui.AreaID]kittui.TabID{}
	}
	m.lastTab[m.tabArea()] = m.activeTab()
}

// enterArea shows an area of the tab line on the sub-tab it showed last, or on its first.
func (m *Model) enterArea(id kittui.AreaID) tea.Cmd {
	shown := m.shownAreas()
	i := slices.IndexFunc(shown, func(a kittui.Area) bool { return a.ID == id })
	switch {
	case i < 0:
		return nil
	case len(shown[i].Tabs) == 0:
		return m.enter(id)
	}
	tab := shown[i].Tabs[0].ID
	if last := m.lastTab[id]; slices.ContainsFunc(shown[i].Tabs, func(t kittui.Tab) bool { return t.ID == last }) {
		tab = last
	}
	if id == m.tabArea() && m.area != areaDetail {
		tab = m.activeTab() // already there: stay on the page shown, whatever the area showed earlier
	}
	return m.showTab(id, tab, false)
}

// ownTabSelector is what shows the page of a sub-tab on a screen that is an area of its own and has pages; nil for any
// other screen.
func (m *Model) ownTabSelector(screen kittui.AreaID) func(kittui.TabID) tea.Cmd {
	switch screen {
	case areaSecurity:
		return m.selectSecurityTab
	case areaSoftware:
		return m.selectSoftwareTab
	case areaBackups:
		return m.selectBackupTab
	case areaNetwork:
		return m.selectNetTab
	}
	return nil
}

// openTab shows the page of a sub-tab and gives the focus to the sub-tab line, as a click on it does. Unsaved
// changes of the open form are asked about first.
func (m *Model) openTab(area kittui.AreaID, tab kittui.TabID) tea.Cmd {
	switch screen := screenOf(area, tab); {
	case area != m.tabArea():
		// Host and Monitoring share a screen, as Deployment and Settings do: another area changes the page below.
	case m.area == areaSettings && screen == areaSettings:
		return m.selectTab(tab)
	case m.area == areaSystem && screen == areaSystem:
		return m.selectSystemTab(tab)
	case m.area == screen && m.ownTabSelector(screen) != nil:
		return m.ownTabSelector(screen)(tab)
	case m.area == screen && screen != areaSettings:
		m.setZone(kittui.ZoneSubtabs)
		return nil
	}
	return m.showTab(area, tab, true)
}

// showTab shows the screen of a sub-tab of another screen. onTab gives the focus to the sub-tab line; else it lies
// where entering the screen puts it.
func (m *Model) showTab(area kittui.AreaID, tab kittui.TabID, onTab bool) tea.Cmd {
	return m.leaveForm(func() tea.Cmd {
		m.dropForm()
		m.keepTab() // before the page changes: a Settings page may stand under another area than the one left
		screen := screenOf(area, tab)
		switch page := settingsPage(tab); {
		case screen == areaSettings && page != m.set.page:
			m.swapChannels(page)
			m.set.page = page
		case screen == areaSystem && systemPage(tab) != m.sys.page:
			m.sys.page, m.sys.changes = systemPage(tab), nil
		case screen == areaSecurity:
			m.sec.page = m.securityTab(tab)
		case screen == areaSoftware:
			m.sw.page = softwarePageOf(tab)
		case screen == areaBackups:
			m.bk.page = m.backupTab(tab)
		case screen == areaNetwork:
			m.ts.nw.page = netPageOf(tab)
		}
		cmd := m.enter(screen)
		if onTab {
			m.setZone(kittui.ZoneSubtabs)
		}
		return cmd
	})
}

// stepTab shows the sub-tab step places after the one shown, with wrap-around.
func (m *Model) stepTab(step int) tea.Cmd {
	for _, a := range m.shownAreas() {
		if a.ID == m.tabArea() && len(a.Tabs) > 0 {
			return m.openTab(a.ID, kittui.StepTab(a, m.activeTab(), step))
		}
	}
	return nil
}

// zones are the focus zones of the screen in their fixed order. An area with a single sub-tab has no sub-tab line in
// the frame, so the focus skips it.
func (m *Model) zones() []kittui.FocusZone {
	zones := m.screenZones()
	if m.fwSectionsShown() && !m.formShown() {
		zones = slices.Insert(slices.Clone(zones), 2, kittui.ZoneSections)
	}
	for _, a := range m.shownAreas() {
		if a.ID == m.tabArea() && len(a.Tabs) == 1 {
			return slices.DeleteFunc(slices.Clone(zones), func(z kittui.FocusZone) bool { return z == kittui.ZoneSubtabs })
		}
	}
	return zones
}
