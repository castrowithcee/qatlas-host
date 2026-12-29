package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// actMenu opens the menu, the overview of all areas with their pages.
const actMenu = kittui.ActionMenu

// navActions are the actions that lead to a place or a window from every page.
func navActions() []kittui.Action {
	return []kittui.Action{std(actMenu, kittui.TextKeyMenu), tuiparts.SidebarAction(), kittui.InboxAction(kittui.LevelLetter, "!"), tuiparts.RemoveAllAction()}
}

func pathNavKeys() kittui.PathNavKeys {
	return kittui.PathNavKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
		Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, CloseOutside: true}
}

// navOpen reports whether the menu is open.
func (m *Model) navOpen() bool { return m.pnav != nil && m.pnav.Open() }

// openNav builds the menu anew, so it always speaks the language in force, and opens it.
func (m *Model) openNav() {
	nav, err := kittui.NewPathNav(pathNavKeys(), m.pageKeys(), m.text)
	if err != nil {
		m.fail(err.Error())
		return
	}
	if nav.OpenOverview(m.frameSpec()) {
		m.pnav = nav
	}
}

// zoneKey handles the keys that open the menu and move the focus between the sidebar and the work area.
func (m *Model) zoneKey(id kittui.ActionID) (tea.Cmd, bool) {
	switch {
	case m.area == areaOverview && m.focus() == kittui.ZoneRows && id != actMenu:
		if cmd, handled := m.overviewKey(id); handled {
			return cmd, true
		}
		return m.tabKey(id)
	case id == actMenu:
		m.openNav()
		return nil, true
	case m.area == areaBackups && m.focus() == kittui.ZoneRows:
		return m.backupsKey(id)
	}
	return m.tabKey(id)
}

// tabKey moves the focus to the next or the previous zone.
func (m *Model) tabKey(id kittui.ActionID) (tea.Cmd, bool) {
	switch id {
	case actNext:
		m.setZone(kittui.CycleZone(m.zones(), m.focus(), 1))
	case actPrev:
		m.setZone(kittui.CycleZone(m.zones(), m.focus(), -1))
	default:
		return nil, false
	}
	return nil, true
}

// navCommon puts the hints of the focus on the sidebar before the common ones.
func (m *Model) navCommon(common []kittui.Hint) []kittui.Hint {
	var nav []kittui.Hint
	if m.onSidebar() {
		nav = append(nav, kittui.Hint{Action: actEnter, Label: kittui.TextKeyEnter, Kind: kittui.HintNavigation},
			kittui.Hint{Action: actNext, Label: textKeyZone, Priority: 3})
	}
	nav = append(nav, kittui.Hint{Action: actMenu, Label: kittui.TextKeyMenu, Priority: 5})
	return append(nav, common...)
}

// navKeyOpen gives a key to the open menu; no key reaches the screen behind it.
func (m *Model) navKeyOpen(msg tea.KeyPressMsg) tea.Cmd {
	if id, ok := m.pageKeys().Match(msg, kittui.InputNavigation); ok && id == actForceQuit {
		return m.quit()
	}
	choice, _ := m.pnav.Update(msg)
	return m.choose(choice)
}

// navMouse is the mouse of the navigation: the open menu takes every click, then the sidebar what hits it. Everything
// else takes the way of the screen.
func (m *Model) navMouse(msg tea.MouseMsg) tea.Cmd {
	if cmd, taken := m.paneInput(msg); taken {
		return cmd
	}
	res := m.mouseMap.Handle(msg) // once for each event: a second time would make a click a double one
	switch {
	case m.win.menu != nil || res.Menu:
		return m.menuMouse(res)
	case m.usageBarClick(res):
		return m.openUsagePage(res.Item)
	case m.navOpen():
		if res.WheelSteps != 0 {
			m.pnav.Wheel(res.WheelSteps)
			return nil
		}
		choice, _ := m.pnav.Click(res)
		return m.choose(choice)
	}
	if cmd, taken := m.sidebarMouse(res); taken {
		return cmd
	}
	return m.overlayMouse(msg, res)
}

// usageBarClick reports whether res is a click on a value of the usage line while the screen takes clicks.
func (m *Model) usageBarClick(res kittui.MouseResult) bool {
	return res.Handled && res.Action == actOpenUsage && m.uncovered()
}
