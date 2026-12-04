package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// stacksBarShown reports whether the Stacks area draws its list or its deploy key view, the screens whose
// actions stand in the bar; the file browser, the changes view and every page over them keep their own.
func (m *Model) stacksBarShown() bool {
	switch {
	case m.area != areaStacks, !m.loaded, m.setupShown(), m.modal != nil, m.clogShown(), m.formShown():
		return false
	case m.set.keyOpen:
		return true
	}
	return m.shownProgress() == nil && m.shownHistory() == nil && m.shownStackFiles() == nil && m.shownChanges() == nil
}

// stacksBarActions are the actions of the marked row of the Stacks area that work now, the most important
// first; the footer keeps the rest.
func (m *Model) stacksBarActions() []kittui.BarAction {
	bar := func(a kittui.ActionID, l kittui.TextID) kittui.BarAction {
		return kittui.BarAction{Action: a, Label: l}
	}
	if m.set.keyOpen {
		return []kittui.BarAction{bar(actEdit, textKeySetKey)}
	}
	if f, ok := m.selectedFolder(); ok {
		out := []kittui.BarAction{bar(actAdd, textKeyAdd)}
		if f.Kind == control.SourceKindRemote {
			out = append(out, bar(actFetch, textKeyFetch), bar(actEdit, textKeyDeployKey))
		} else {
			out = append(out, bar(actRemote, textKeyRemote))
		}
		return append(out, bar(actRemove, textKeyRelease))
	}
	id, ok := m.list.Selected()
	if !ok || len(m.rows) == 0 {
		return nil
	}
	out := []kittui.BarAction{bar(actDeploy, textKeyDeploy), bar(actUpdate, textKeyUpdate)}
	if f, _, ok := m.rowFolder(); ok && m.folderChanged(f) {
		out = append(out, bar(actChanges, textKeyChanges))
	}
	if m.resumable(m.rows[id].engine, m.rows[id].name) {
		out = append(out, bar(actResume, textKeyResume))
	} else {
		out = append(out, bar(actPause, textKeyPause))
	}
	out = append(out, m.cancelBarActions()...)
	return append(out, bar(actCheck, textKeyCheck), bar(actCheckAll, textKeyCheckAll))
}
