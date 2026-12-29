package tui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// zones are the focus zones of the screen in their fixed order: the sidebar and the content.
func (m *Model) zones() []kittui.FocusZone {
	switch {
	case m.formShown() && m.set.form.isPage():
		// A page is its form, and the focus can leave it for the sidebar.
		return []kittui.FocusZone{kittui.ZoneSidebar, kittui.ZoneForm}
	case m.formShown():
		return []kittui.FocusZone{kittui.ZoneForm}
	case m.area == areaControl && m.ctl.Open():
		return []kittui.FocusZone{kittui.ZoneSidebar, kittui.ZoneDetail}
	case m.area == areaControl:
		return []kittui.FocusZone{kittui.ZoneSidebar, kittui.ZoneRows}
	case m.clogShown(), m.doctorShown():
	case m.area == areaDetail && m.pick == nil:
		return []kittui.FocusZone{kittui.ZoneSidebar, kittui.ZoneDetail}
	case m.area == areaSettings && m.set.activeList() == nil,
		m.area == areaStacks && m.set.keyOpen,
		m.area == areaContainers && m.ctv.open,
		m.proposalsPage() && m.pv.open:
		return []kittui.FocusZone{kittui.ZoneSidebar, kittui.ZoneDetail}
	}
	return []kittui.FocusZone{kittui.ZoneSidebar, kittui.ZoneRows}
}

// focus is the zone that has the focus: the chosen one, or the content when the screen has no such zone.
func (m *Model) focus() kittui.FocusZone {
	zones := m.zones()
	if slices.Contains(zones, m.zone) {
		return m.zone
	}
	return zones[len(zones)-1]
}

// setZone moves the focus; a list shows its marked row as focused only while the sidebar has not the focus.
func (m *Model) setZone(z kittui.FocusZone) {
	m.zone = z
	m.cards.marks.Mark("")
	lists := append(m.stackLists(), m.runsList, m.ctList, m.propList, m.inbox.list, m.sec.an.list, m.sec.bn.list)
	if m.set != nil {
		lists = append(lists, m.set.credList, m.set.notifyList.List)
	}
	if m.sys != nil {
		lists = append(lists, m.sys.userList, m.sys.groupList, m.sys.changes, m.sys.jrnl.list, m.sys.hlog.list, m.sys.hlog.dlist, m.sys.upd.list)
	}
	if m.pick != nil {
		lists = append(lists, m.pick.list)
	}
	inside := z != kittui.ZoneSidebar
	for _, l := range lists {
		if l != nil {
			l.SetFocused(inside)
		}
	}
	m.ctl.SetFocused(inside)
	// Of the engine sections only the marked one shows its cursor, so the screen never shows two.
	for _, s := range m.secs {
		if s.list != nil && s.list != m.list {
			s.list.SetFocused(false)
		}
	}
	for _, s := range m.ct.secs {
		if s.list != nil && s.list != m.ctList {
			s.list.SetFocused(false)
		}
	}
}
