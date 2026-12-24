package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// stacksButtonsShown reports whether the Stacks area draws its list or its deploy key view, the screens whose
// main actions stacksButtons gives; the file browser, the changes view and every page over them keep their own.
func (m *Model) stacksButtonsShown() bool {
	switch {
	case m.area != areaStacks, !m.loaded, m.setupShown(), m.modal != nil, m.clogShown(), m.formShown():
		return false
	case m.set.keyOpen:
		return true
	}
	return m.shownProgress() == nil && m.shownHistory() == nil && m.shownStackFiles() == nil && m.shownChanges() == nil && m.shownHeld() == nil
}

// stacksButtons are the actions of the marked row of the Stacks area that work now, the most important
// first.
func (m *Model) stacksButtons() []kittui.Hint {
	if c := m.shownChanges(); c != nil {
		return m.changesButtons(c)
	}
	if v := m.shownHeld(); v != nil {
		return m.heldButtons(v)
	}
	if !m.stacksButtonsShown() {
		return nil
	}
	return append(m.heldListHint(), m.stackListButtons()...)
}

// stackListButtons are the actions of the marked row, or of the deploy key view.
func (m *Model) stackListButtons() []kittui.Hint {
	if m.set.keyOpen {
		return []kittui.Hint{pageButton(actEdit, textKeySetKey)}
	}
	if f, ok := m.selectedFolder(); ok {
		out := []kittui.Hint{pageButton(actAdd, textKeyAdd)}
		if f.Kind == control.SourceKindRemote {
			out = append(out, pageButton(actFetch, textKeyFetch), pageButton(actEdit, textKeyDeployKey))
		} else {
			out = append(out, pageButton(actRemote, textKeyRemote))
		}
		return append(out, pageButton(actRemove, textKeyRelease))
	}
	id, ok := m.list.Selected()
	if !ok || len(m.rows) == 0 {
		return nil
	}
	out := []kittui.Hint{pageButton(actDeploy, textKeyDeploy), pageButton(actUpdate, textKeyUpdate)}
	if f, _, ok := m.rowFolder(); ok && m.folderChanged(f) {
		out = append(out, pageButton(actChanges, textKeyChanges))
	}
	if m.resumable(m.rows[id].engine, m.rows[id].name) {
		out = append(out, pageButton(actResume, textKeyResume))
	} else {
		out = append(out, pageButton(actPause, textKeyPause))
	}
	out = append(out, m.cancelHints()...)
	return append(out, pageButton(actCheck, textKeyCheck), pageButton(actCheckAll, textKeyCheckAll))
}
