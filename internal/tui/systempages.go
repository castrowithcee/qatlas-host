package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// readList is the list of a page that reads its own data, nil until it was read; ok is false for the other pages.
func (s *systemState) readList() (l *kittui.List, ok bool) {
	switch {
	case s.page == pageProposals:
		return s.prop.shown(), true
	case s.page == pageStations:
		return s.stn.activeList(), true
	case s.page == pageChanges:
		return s.jrnl.shown(), true
	case s.page == pageLog:
		return s.hlog.readList(), true
	case s.page == pageUpdates:
		return s.updatesList(), true
	case s.page == pageServices:
		return s.svc.activeList(), true
	case s.page == pageLogs:
		return s.logs.shown(), true
	case s.page == pageResources:
		return s.res.list, true
	}
	return nil, false
}

// userAction is the action of a key on the users page; nil for a key that is none there.
func (m *Model) userAction(id kittui.ActionID) func() tea.Cmd {
	switch id {
	case actAdd:
		return func() tea.Cmd { return m.openForm(m.userCreateForm()) }
	case actEdit:
		return m.openChanges
	case actRemove:
		return m.openUserDelete
	}
	return nil
}

// groupAction is the action of a key on the groups page; nil for a key that is none there.
func (m *Model) groupAction(id kittui.ActionID) func() tea.Cmd {
	switch id {
	case actAdd:
		return func() tea.Cmd { return m.openForm(m.groupCreateForm()) }
	case actEdit:
		return m.openGroupMembers
	case actRename:
		return m.openGroupRename
	case actRemove:
		return m.askGroupDelete
	}
	return nil
}

// showSystemPage starts what the page shown reads on its own. The action log is read when its page opens for the
// first time and when the host was changed from here since. The journal is read on its own only by an interface
// that runs as root, where no password is asked; otherwise R reads it.
func (m *Model) showSystemPage() tea.Cmd {
	s := m.sys
	switch s.page {
	case pageChanges:
		if m.euid() == 0 && (!s.jrnl.read || s.jrnl.stale) {
			return m.readJournal()
		}
	case pageLog:
		return m.showHostLog()
	case pageProposals:
		return m.showHostProposals()
	case pageUpdates:
		return m.showUpdates()
	case pageStations:
		return m.showStations()
	case pageServices:
		return m.showServices()
	case pageFolders:
		return m.showFolders()
	case pageLogs:
		return m.showLogs()
	case pageResources:
		return m.showResources()
	case pageUsage:
		return m.readUsageHistory()
	}
	return nil
}

// showUpdates reads the updates when their page opens and they are neither read nor being read.
func (m *Model) showUpdates() tea.Cmd {
	if !m.sys.upd.read && !m.sys.upd.reading {
		return m.readUpdates()
	}
	return nil
}

// showServices reads the services when their page opens and they are not read yet or older than the host.
func (m *Model) showServices() tea.Cmd {
	if !m.sys.svc.read || m.sys.svc.stale {
		return m.readServices()
	}
	return nil
}

// showHostLog reads the log of the chosen service when its page opens, and the action log when it is not read yet
// or older than the host.
func (m *Model) showHostLog() tea.Cmd {
	h := &m.sys.hlog
	if h.svc != "" {
		if d := h.dep[h.svc]; d == nil || !d.read {
			return m.readDeployLog(h.svc)
		}
		return nil
	}
	if !h.read || h.stale {
		return m.readHostLog()
	}
	return nil
}

// reloadSystemPage reads what the page shown holds beyond the accounts, as on R.
func (m *Model) reloadSystemPage() tea.Cmd {
	switch m.sys.page {
	case pageChanges:
		return m.readJournal()
	case pageLog:
		if m.sys.hlog.svc != "" {
			return m.readDeployLog(m.sys.hlog.svc)
		}
		return m.readHostLog()
	case pageProposals:
		return m.readHostProposals()
	case pageUpdates:
		return m.readUpdates()
	case pageStations:
		return tea.Batch(m.readStations(), m.readStationAccess(), m.readStationView())
	case pageServices:
		return m.reloadServices()
	case pageFolders:
		return m.reloadFolders()
	case pageLogs:
		return m.readLogs()
	case pageResources:
		return m.readResources()
	case pageUsage:
		return m.readUsageHistory()
	}
	return nil
}
