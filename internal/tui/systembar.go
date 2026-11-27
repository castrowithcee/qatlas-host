package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// systemBarActions are the actions of the System area that go for the marked row, in the order of the bar, the
// most important first. It follows the logic of the key line, which leaves these out while the bar shows them.
func (m *Model) systemBarActions() []kittui.BarAction {
	s := m.sys
	if !s.loaded || s.changes != nil {
		return nil
	}
	if l := s.activeList(); l != nil && l.Searching() {
		return nil
	}
	btn := func(a kittui.ActionID, l kittui.TextID) kittui.BarAction {
		return kittui.BarAction{Action: a, Label: l}
	}
	del := kittui.BarAction{Action: actRemove, Label: textKeyDelete, Kind: kittui.ButtonDanger}
	switch s.page {
	case pageUsers:
		out := []kittui.BarAction{btn(actAdd, textKeyNewUser)}
		if _, ok := m.selectedUser(); ok {
			out = append(out, btn(actEdit, textKeyChange), del)
		}
		return out
	case pageGroups:
		out := []kittui.BarAction{btn(actAdd, textKeyNewGroup)}
		if _, ok := m.selectedGroup(); ok {
			out = append(out, btn(actEdit, textKeyMembers), btn(actRename, textKeyRename), del)
		}
		return out
	case pageFolders:
		if _, ok := m.changeableFolder(); ok && s.fold.asked != "" {
			return []kittui.BarAction{btn(actEdit, textKeyChange)}
		}
	case pageProposals:
		if info, ok := m.selectedHostProposal(); ok && info.State == control.ProposalOpen {
			out := []kittui.BarAction(nil)
			switch {
			case info.Kind != control.ProposalKindCommand:
				out = append(out, btn(actApprove, textKeyApprove))
			case m.free.enabled:
				out = append(out, btn(actApprove, textFreeKeyRun))
			}
			return append(out, btn(actReject, textKeyReject))
		}
	case pageChanges:
		if e, ok := m.selectedJournal(); ok && s.jrnl.read && e.undoable() {
			return []kittui.BarAction{btn(actEnter, textKeyUndo)}
		}
	case pageLog:
		if len(s.hlog.shownRows()) > 0 {
			return []kittui.BarAction{btn(actSaveLog, textKeySaveLog)}
		}
	}
	return nil
}
