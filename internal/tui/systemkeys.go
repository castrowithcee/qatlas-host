package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The keys and the key line of the System screen, the pages of Host and Monitoring.

// systemTyped gives a key to the list shown, or to the file browser; enter on a user opens the choice of a change,
// on a change picks it, and on a group opens its members.
func (m *Model) systemTyped(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	s := m.sys
	if s.page == pageUsage {
		return m.usageTyped(msg)
	}
	l := s.activeList()
	if l == nil {
		return m.foldersTyped(msg)
	}
	open, handled := l.Update(msg)
	if open == "" {
		return nil, handled
	}
	switch {
	case s.changes != nil:
		return m.pickChange(string(open)), true
	case s.page == pageUsers:
		return m.openChanges(), true
	case s.page == pageGroups:
		return m.openGroupMembers(), true
	case s.page == pageChanges:
		return m.askUndo(), true
	case s.page == pageProposals:
		return m.askHostProposal(false), true
	case s.page == pageStations && s.stn.open != nil:
		return m.openStationPermOn(), true
	case s.page == pageStations:
		return m.openStationPerms(), true
	case s.page == pageServices:
		return m.openService(), true
	case s.page == pageLogs:
		return m.logsOpen(), true
	case s.page == pageResources:
		return m.resourcesOpen(), true
	}
	return nil, handled
}

// systemAction acts on a letter of the System area; handled is false for a key that is none here.
func (m *Model) systemAction(id kittui.ActionID) (tea.Cmd, bool) {
	s := m.sys
	if s.changes != nil {
		return nil, false
	}
	var act func() tea.Cmd
	switch {
	case s.page == pageUsers:
		act = m.userAction(id)
	case s.page == pageGroups:
		act = m.groupAction(id)
	case s.page == pageFolders:
		return m.pageFolderAction(id)
	case s.page == pageProposals || s.page == pageStations:
		act = m.hostPageAction(id)
	case s.page == pageServices:
		act = m.serviceAction(id)
	case s.page == pageUpdates:
		act = m.updatesAction(id)
	case s.page == pageLogs:
		act = m.logsAction(id)
	case s.page == pageResources:
		act = m.resourcesAction(id)
	case s.page == pageUsage:
		act = m.usageAction(id)
	default:
		return nil, false
	}
	if act == nil {
		return nil, false
	}
	if s.busy {
		m.warn(m.text.Lookup(textActionBusy))
		return nil, true
	}
	return act(), true
}

// systemBack is esc in the System area: it closes the choice of a change, clears a search, then leads to the
// sub-tab line.
func (m *Model) systemBack(msg tea.KeyPressMsg) tea.Cmd {
	s := m.sys
	switch m.focus() {
	case kittui.ZoneTabs:
	case kittui.ZoneSubtabs:
		m.setZone(kittui.ZoneTabs)
	default:
		if s.changes != nil {
			if _, handled := s.changes.Update(msg); !handled {
				s.changes = nil
			}
			return nil
		}
		if s.page == pageServices && s.svc.open != nil {
			s.svc.open = nil
			return nil
		}
		if s.page == pageStations && s.stn.open != nil {
			s.stn.open = nil
			return nil
		}
		if s.page == pageLogs && m.logsBack(msg) {
			return nil
		}
		if l := s.activeList(); l != nil {
			m.back(l, msg)
		} else if s.page == pageFolders {
			return m.foldersBack(msg)
		} else {
			m.setZone(m.above())
		}
	}
	return nil
}

// systemFooter is the key line of the System area.
func (m *Model) systemFooter(common []kittui.Hint) []kittui.Hint {
	s := m.sys
	var own []kittui.Hint
	if m.stepsPages() {
		own = append(own, kittui.Hint{Action: actLeft, Label: textKeyPrevPage, Priority: 3},
			kittui.Hint{Action: actRight, Label: textKeyNextPage, Priority: 3})
	}
	switch {
	case s.changes != nil:
		if s.changes.Searching() {
			return []kittui.Hint{{Action: actEnter, Label: textFilterKeep}, {Action: actBack, Label: textFilterClear}}
		}
		return append([]kittui.Hint{{Action: actEnter, Label: textKeyPick}, {Action: actBack, Label: kittui.TextKeyBack, Priority: 1}},
			common...)
	case s.page == pageUsage:
		return m.usageFooter(own, common)
	case !s.loaded:
		return append(own, common...)
	case s.page == pageFolders:
		return append(append(own, m.foldersFooter()...), common...)
	case s.page != pageUsers && s.page != pageGroups:
		return m.readPageFooter(own, common)
	case s.page == pageUsers:
		own = append(own, kittui.Hint{Action: actAdd, Label: textKeyNewUser, Priority: 3})
		if _, ok := m.selectedUser(); ok {
			own = append(own, kittui.Hint{Action: actEdit, Label: textKeyChange, Priority: 3},
				kittui.Hint{Action: actRemove, Label: textKeyDelete, Priority: 3})
		}
		return m.listFooter(s.userList, len(s.users), textKeyChange, append(own, common...))
	}
	own = append(own, kittui.Hint{Action: actAdd, Label: textKeyNewGroup, Priority: 3})
	if _, ok := m.selectedGroup(); ok {
		own = append(own, kittui.Hint{Action: actEdit, Label: textKeyMembers, Priority: 3},
			kittui.Hint{Action: actRename, Label: textKeyRename, Priority: 3},
			kittui.Hint{Action: actRemove, Label: textKeyDelete, Priority: 3})
	}
	return m.listFooter(s.groupList, len(s.groups), textKeyMembers, append(own, common...))
}

// systemPosition is the position text of the header.
func (m *Model) systemPosition() string {
	if p := &m.sys.use; m.sys.page == pageUsage && p.total > p.rows && p.rows > 0 {
		return strconv.Itoa(min(p.top+p.rows, p.total)) + "/" + strconv.Itoa(p.total)
	}
	l := m.sys.activeList()
	if !m.sys.loaded || l == nil {
		return ""
	}
	return l.Position()
}

// readPageFooter is the key line of a System page that reads its own data.
func (m *Model) readPageFooter(own, common []kittui.Hint) []kittui.Hint {
	switch m.sys.page {
	case pageChanges:
		return m.changesFooter(own, common)
	case pageLog:
		return m.hostLogFooter(own, common)
	case pageProposals:
		return m.hostProposalFooter(own, common)
	case pageUpdates:
		return m.updatesFooter(own, common)
	case pageStations:
		return m.stationFooter(own, common)
	case pageServices:
		return m.servicesFooter(own, common)
	case pageLogs:
		return m.logsFooter(own, common)
	case pageResources:
		return m.resourcesFooter(own, common)
	}
	return append(own, common...)
}
