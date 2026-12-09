package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func barButton(a kittui.ActionID, l kittui.TextID) kittui.BarAction {
	return kittui.BarAction{Action: a, Label: l}
}

// barDelete is the delete button; it is the one danger button of the System area.
func barDelete() kittui.BarAction {
	return kittui.BarAction{Action: actRemove, Label: textKeyDelete, Kind: kittui.ButtonDanger}
}

// systemBarActions are the actions of the System area that go for the marked row, in the order of the bar, the
// most important first. It follows the logic of the key line, which leaves these out while the bar shows them.
func (m *Model) systemBarActions() []kittui.BarAction {
	if !m.systemBarOpen() {
		return nil
	}
	switch m.sys.page {
	case pageUsers:
		return m.userBarActions()
	case pageGroups:
		return m.groupBarActions()
	case pageFolders:
		return m.folderBarActions()
	case pageProposals:
		return m.hostProposalBarActions()
	case pageStations:
		return m.stationBarActions()
	case pageServices:
		return m.serviceBarActions()
	case pageUpdates:
		return m.updatesBarActions()
	case pageChanges:
		return m.changeBarActions()
	case pageLog:
		return m.logBarActions()
	case pageLogs:
		return m.logsBarActions()
	case pageResources:
		return m.resourcesBarActions()
	}
	return nil
}

// systemBarOpen is whether the page takes the keys of its rows: it is read and neither the choice of a change
// nor a search is open.
func (m *Model) systemBarOpen() bool {
	s := m.sys
	if !s.loaded || s.changes != nil {
		return false
	}
	l := s.activeList()
	return l == nil || !l.Searching()
}

func (m *Model) folderBarActions() []kittui.BarAction {
	if _, ok := m.changeableFolder(); ok && m.sys.fold.asked != "" {
		return []kittui.BarAction{barButton(actEdit, textKeyChange), barButton(actACL, textKeyACL)}
	}
	return nil
}

func (m *Model) changeBarActions() []kittui.BarAction {
	if e, ok := m.selectedJournal(); ok && m.sys.jrnl.read && e.undoable() {
		return []kittui.BarAction{barButton(actEnter, textKeyUndo)}
	}
	return nil
}

func (m *Model) logBarActions() []kittui.BarAction {
	if len(m.sys.hlog.shownRows()) > 0 {
		return []kittui.BarAction{barButton(actSaveLog, textKeySaveLog)}
	}
	return nil
}

func (m *Model) userBarActions() []kittui.BarAction {
	out := []kittui.BarAction{barButton(actAdd, textKeyNewUser)}
	if _, ok := m.selectedUser(); ok {
		out = append(out, barButton(actEdit, textKeyChange), barDelete())
	}
	return out
}

func (m *Model) groupBarActions() []kittui.BarAction {
	out := []kittui.BarAction{barButton(actAdd, textKeyNewGroup)}
	if _, ok := m.selectedGroup(); ok {
		out = append(out, barButton(actEdit, textKeyMembers), barButton(actRename, textKeyRename), barDelete())
	}
	return out
}

func (m *Model) hostProposalBarActions() []kittui.BarAction {
	info, ok := m.selectedHostProposal()
	if !ok || info.State != control.ProposalOpen {
		return nil
	}
	var out []kittui.BarAction
	switch {
	case info.Kind != control.ProposalKindCommand:
		out = append(out, barButton(actApprove, textKeyApprove))
	case m.free.enabled:
		out = append(out, barButton(actApprove, textFreeKeyRun))
	}
	return append(out, barButton(actReject, textKeyReject))
}
