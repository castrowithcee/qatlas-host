package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// actMenu is the menu key, which opens the action overview as the command key does.
const actMenu = kittui.ActionMenu

// navActions are the actions that lead to a place or a window from every page.
func navActions() []kittui.Action {
	return []kittui.Action{std(actMenu, kittui.TextKeyMenu), tuiparts.SidebarAction(), kittui.InboxAction(kittui.LevelLetter, "!"), tuiparts.RemoveAllAction()}
}

// zoneKey handles the keys of the overview and the ones that move the focus between the sidebar and the work area.
func (m *Model) zoneKey(id kittui.ActionID) (tea.Cmd, bool) {
	switch {
	case m.area == areaOverview && m.focus() == kittui.ZoneRows:
		if cmd, handled := m.overviewKey(id); handled {
			return cmd, true
		}
		return m.tabKey(id)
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
	return append(nav, common...)
}

// navMouse is the mouse of the navigation: the sidebar takes what hits it. Everything else takes the way of the
// screen.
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
