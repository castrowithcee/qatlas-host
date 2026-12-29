package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// actSidebar collapses the sidebar and expands it.
const actSidebar = kittui.ActionSidebar

// sidebarSaveCause names the failed save of the sidebar in the messages.
const sidebarSaveCause = "sidebar.save"

// rememberSidebar keeps what the person chose for the sidebar on the device.
func (m *Model) rememberSidebar(width int, collapsed bool) {
	m.prefs.SidebarWidth, m.prefs.SidebarCollapsed = width, collapsed
	if m.savePrefs == nil {
		return
	}
	if err := m.savePrefs(m.prefs); err != nil {
		m.failAs(sidebarSaveCause, m.text.Lookup(textGeneralSaveFailed, err.Error()))
		return
	}
	m.msgs.Settle(sidebarSaveCause)
}

// onSidebar reports whether the focus lies on the sidebar, not in the work area.
func (m *Model) onSidebar() bool { return m.focus() == kittui.ZoneSidebar }

// sidebarOpen reports whether the sidebar lies over the content, which then takes no input.
func (m *Model) sidebarOpen() bool { return m.sidebar.Open(m.width) && m.uncovered() }

// uncovered reports whether nothing stands over the page and takes its keys and clicks.
func (m *Model) uncovered() bool {
	return m.modal == nil && !m.set.pane.open && !m.helpOpen && m.msgs.window == nil && m.cmdline == nil && m.win.menu == nil && !m.navOpen() &&
		!m.overlayOpen() && !m.doctorConfirming()
}

// sidebarKey gives a key to the sidebar while it has the focus or lies over the content, and collapses or expands it
// wherever the focus is; taken is false for a key it leaves to the page.
func (m *Model) sidebarKey(msg tea.KeyPressMsg) (cmd tea.Cmd, taken bool) {
	if !m.uncovered() || m.input() != kittui.InputNavigation {
		return nil, false
	}
	if m.pageKeys().Is(msg, actSidebar, kittui.InputNavigation) {
		m.sidebar.Act(m.frame(), m.frameSpec(), actSidebar)
		return nil, true
	}
	if !m.sidebarOpen() && !m.onSidebar() {
		return nil, false
	}
	to, taken := m.sidebar.Update(m.frame(), m.frameSpec(), msg)
	if m.shows(to) {
		// Enter on the page shown leads into it.
		m.setZone(kittui.StepZoneLevel(m.zones(), kittui.ZoneSidebar, 1))
		return nil, true
	}
	return m.choose(to), taken
}

// shows reports whether the page of a choice is the one shown. The entry around the pages of a stack leads back to the
// list instead.
func (m *Model) shows(c kittui.PathChoice) bool {
	return c.Area != "" && c.Area == m.tabArea() && (c.Tab == "" || c.Tab == m.activeTab()) &&
		(c.Section == m.activeSection() || c.Section == "" && m.area != areaDetail)
}

// closeSidebar takes a sidebar that lies over the content away once a question, a result or the settings came up.
func (m *Model) closeSidebar() {
	if m.modal != nil || m.set.pane.open {
		m.sidebar.Act(nil, kittui.FrameSpec{Width: m.width}, actBack)
	}
}

// sidebarMouse handles a click on the sidebar and the wheel over it. While it lies over the content, nothing else gets
// the mouse; the open list of a form gets every click before it.
func (m *Model) sidebarMouse(res kittui.MouseResult) (cmd tea.Cmd, taken bool) {
	if !m.uncovered() || m.unfolded() != nil {
		return nil, false
	}
	open := m.sidebarOpen()
	if res.WheelSteps != 0 {
		if res.Handled && res.Zone == kittui.ZoneSidebar {
			m.sidebar.Wheel(m.frame(), m.frameSpec(), res.WheelSteps)
			return nil, true
		}
		return nil, open
	}
	to, taken := m.sidebar.Click(m.frame(), m.frameSpec(), res)
	if taken {
		m.sel.Clear()
	}
	return m.choose(to), taken || open
}

// choose shows the place a choice of the sidebar or of the menu names and leaves the focus on the sidebar, but where the
// settings opened over the page; the zero value is none.
func (m *Model) choose(c kittui.PathChoice) tea.Cmd {
	if c.Area == "" {
		return nil
	}
	var cmd tea.Cmd
	switch {
	case c.Section != "":
		cmd = m.openSection(c)
	case c.Tab != "":
		cmd = m.openTab(c.Area, c.Tab)
	case c.Area != m.tabArea() || m.area == areaDetail:
		cmd = m.areaClick(c.Area)
	}
	if m.modal == nil && !m.set.pane.open {
		m.setZone(kittui.ZoneSidebar)
	}
	return cmd
}

// openSection shows a section of the stack detail or of the Firewall page, the latter from any page.
func (m *Model) openSection(c kittui.PathChoice) tea.Cmd {
	switch {
	case c.Area == areaSecurity && !m.fwSectionsShown():
		return m.leaveForm(func() tea.Cmd {
			m.sec.fwSec = c.Section
			return m.openTab(c.Area, c.Tab)
		})
	case c.Area == areaSecurity:
		return m.selectFwSection(c.Section)
	case m.area == areaDetail:
		return m.selectDetailTab(c.Section)
	}
	return nil
}
