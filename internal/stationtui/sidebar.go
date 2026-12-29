package stationtui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// sidebarSaveCause names the failed save of the sidebar in the messages.
const sidebarSaveCause = "sidebar.save"

// rememberSidebar keeps what the person chose for the sidebar on the device.
func (m *model) rememberSidebar(width int, collapsed bool) {
	m.prefs.SidebarWidth, m.prefs.SidebarCollapsed = width, collapsed
	if m.SavePrefs == nil {
		return
	}
	if err := m.SavePrefs(m.prefs); err != nil {
		m.msgs.Report(m.now(), sidebarSaveCause, kittui.MessageError,
			m.text.Lookup(kittui.TextError, m.text.Lookup(textGeneralSaveFailed, err.Error())))
		return
	}
	m.msgs.Settle(sidebarSaveCause)
}

// sidebarKey gives a key to the sidebar while it has the focus or lies over the content, and collapses or expands it
// wherever the focus is; false for a key it leaves to the page. No window stands over the page here.
func (m *model) sidebarKey(msg tea.KeyPressMsg) bool {
	if m.input() != kittui.InputNavigation {
		return false
	}
	if m.pageKeys().Is(msg, kittui.ActionSidebar, kittui.InputNavigation) {
		m.sidebar.Act(m.frame(), m.frameSpec(), kittui.ActionSidebar)
		return true
	}
	if !m.sidebar.Open(m.width) && !m.onSidebar() {
		return false
	}
	to, taken := m.sidebar.Update(m.frame(), m.frameSpec(), msg)
	if to.Area == m.area {
		m.zone = m.workZone() // Enter on the page shown leads into it.
		return true
	}
	m.pickPlace(to)
	return taken
}

// closeSidebar takes a sidebar that lies over the content away once a window came up.
func (m *model) closeSidebar() {
	if m.windows.Active() {
		m.sidebar.Act(nil, kittui.FrameSpec{Width: m.width}, kittui.ActionBack)
	}
}

// sidebarMouse handles a click on the sidebar and the wheel over it. While it lies over the content, nothing else gets
// the mouse; the open list of a form gets every click before it.
func (m *model) sidebarMouse(res kittui.MouseResult) bool {
	if m.area == areaPlatform && m.general.Unfolded() {
		return false
	}
	open := m.sidebar.Open(m.width)
	if res.Menu {
		return open
	}
	if res.WheelSteps != 0 {
		if res.Handled && res.Zone == kittui.ZoneSidebar {
			m.sidebar.Wheel(m.frame(), m.frameSpec(), res.WheelSteps)
			return true
		}
		return open
	}
	to, taken := m.sidebar.Click(m.frame(), m.frameSpec(), res)
	m.pickPlace(to)
	return taken || open
}
