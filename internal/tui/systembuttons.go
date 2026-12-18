package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// systemButtons are the actions of the System area that go for the marked row, in the order of the bar, the
// most important first. It follows the logic of the key line, which leaves these out while the bar shows them.
func (m *Model) systemButtons() []kittui.Hint {
	if !m.systemButtonsOpen() {
		return nil
	}
	switch m.sys.page {
	case pageUsers:
		return m.userButtons()
	case pageGroups:
		return m.groupButtons()
	case pageFolders:
		return m.folderButtons()
	case pageProposals:
		return m.hostProposalButtons()
	case pageStations:
		return m.stationButtons()
	case pageServices:
		return m.serviceHints()
	case pageUpdates:
		return m.updatesButtons()
	case pageChanges:
		return m.changeButtons()
	case pageLog:
		return m.logButtons()
	case pageLogs:
		return m.logsHints()
	case pageResources:
		return m.resourcesButtons()
	}
	return nil
}

// systemButtonsOpen is whether the page takes the keys of its rows: it is read and neither the choice of a change
// nor a search is open.
func (m *Model) systemButtonsOpen() bool {
	s := m.sys
	if !s.loaded || s.changes != nil {
		return false
	}
	l := s.activeList()
	return l == nil || !l.Searching()
}

func (m *Model) folderButtons() []kittui.Hint {
	if _, ok := m.changeableFolder(); ok && m.sys.fold.asked != "" {
		return []kittui.Hint{pageButton(actEdit, textKeyChange), pageButton(actACL, textKeyACL)}
	}
	return nil
}

func (m *Model) changeButtons() []kittui.Hint {
	if e, ok := m.selectedJournal(); ok && m.sys.jrnl.read && e.undoable() {
		return []kittui.Hint{pageButton(actEnter, textKeyUndo)}
	}
	return nil
}

func (m *Model) logButtons() []kittui.Hint {
	if len(m.sys.hlog.shownRows()) > 0 {
		return []kittui.Hint{pageButton(actSaveLog, textKeySaveLog)}
	}
	return nil
}

func (m *Model) userButtons() []kittui.Hint {
	out := []kittui.Hint{pageButton(actAdd, textKeyNewUser)}
	if _, ok := m.selectedUser(); ok {
		out = append(out, pageButton(actEdit, textKeyChange), dangerButton(actRemove, textKeyDelete))
	}
	return out
}

func (m *Model) groupButtons() []kittui.Hint {
	out := []kittui.Hint{pageButton(actAdd, textKeyNewGroup)}
	if _, ok := m.selectedGroup(); ok {
		out = append(out, pageButton(actEdit, textKeyMembers), pageButton(actRename, textKeyRename), dangerButton(actRemove, textKeyDelete))
	}
	return out
}

func (m *Model) hostProposalButtons() []kittui.Hint {
	info, ok := m.selectedHostProposal()
	if !ok || info.State != control.ProposalOpen {
		return nil
	}
	var out []kittui.Hint
	switch {
	case info.Kind != control.ProposalKindCommand:
		out = append(out, pageButton(actApprove, textKeyApprove))
	case m.free.enabled:
		out = append(out, pageButton(actApprove, textFreeKeyRun))
	}
	return append(out, pageButton(actReject, textKeyReject))
}
