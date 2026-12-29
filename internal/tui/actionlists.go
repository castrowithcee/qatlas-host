package tui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// overviewLeftOut are the actions the action overview never lists: the moves.
var overviewLeftOut = []kittui.ActionID{actUp, actDown, actLeft, actRight, actFirst, actLast, actPageUp, actPageDown}

// everywhereActions are the actions of "Everywhere" in their order.
var everywhereActions = []kittui.ActionID{actHelp, actCommand, actMenu, actSidebar, actWork, kittui.ActionInbox, actReload, actSelfUpdate,
	actQuit, actForceQuit, actBack, kittui.ActionActions}

// stacksListActions act on the Stacks list as a whole, stackActions on the ticked stacks or else the marked one.
var (
	stacksListActions = []kittui.ActionID{actAdd, actStackImport, actCheckAll, actSetupDeploy, actNext, actPrev}
	stackActions      = []kittui.ActionID{actUpdate, actDeploy, actPause, actUnpause, actPin, actUnpin, actResume,
		actCheck, actStackStart, actStackStop, actStackRestart}
)

// overviewLists are the rows of "This screen", the actions the hints of the screen offer right now, and the
// actions of "Everywhere" that act here.
func (m *Model) overviewLists(keys *kittui.Keymap) (screen []kittui.ActionOverviewRow, everywhere []kittui.ActionID) {
	first := map[kittui.ActionID]kittui.ActionID{}
	for _, a := range keys.Actions() {
		if a.SecondWayOf != "" {
			first[a.ID] = a.SecondWayOf
		}
	}
	hints, row, stacks := m.screenHints()
	hinted := map[kittui.ActionID]bool{}
	for _, h := range hints {
		id := h.Action
		if f, ok := first[id]; ok {
			id = f
		}
		_, seen := keys.KeyLabel(id)
		if hinted[id] || !seen {
			continue
		}
		hinted[id] = true
		if r, ok := screenRow(id, h.Label, row, stacks); ok {
			if e := m.detailsExplain(id, h.Label, row); e != "" {
				r.Explain = e
			}
			screen = append(screen, r)
		}
	}
	for _, id := range everywhereActions {
		if m.actsEverywhere(id, hinted) {
			everywhere = append(everywhere, id)
		}
	}
	return screen, everywhere
}

// screenHints are the hints of the screen with what acts there without a hint, and the subsections of the Stacks
// list. A question shows the hints of its answers, as only they act under it.
func (m *Model) screenHints() (hints []kittui.Hint, row, stacks kittui.TextID) {
	hints = slices.Clone(m.commandHints())
	if m.modal != nil {
		hints = m.modal.dialog.Hints()
	}

	// Where tab moves the focus to the next part of the screen, shift+tab moves it back.
	if i := slices.IndexFunc(hints, func(h kittui.Hint) bool { return h.Action == actNext && h.Label == textKeyZone }); i >= 0 {
		hints = slices.Insert(hints, i+1, kittui.Hint{Action: actPrev, Label: textKeyZone})
	}
	// The keys of the lists of the System area do not reach them while the sidebar has the focus.
	if m.onSystemLists() && m.onSidebar() {
		hints = slices.DeleteFunc(hints, func(h kittui.Hint) bool { return h.Action == actSearch })
	}
	if !slices.ContainsFunc(hints, func(h kittui.Hint) bool { return h.Action == actEnter }) {
		hints = append(hints, m.enterHints()...)
	}
	row, stacks = m.stacksSections()
	if row == sectionFolderRow {
		// Space ticks the stacks of the folder, and the stack actions act on the ticked ones.
		hints = append(hints, kittui.Hint{Action: actToggle})
		if stacks != "" {
			hints = append(hints, kittui.Hint{Action: actUpdate}, kittui.Hint{Action: actDeploy})
		}
	}
	return hints, row, stacks
}

// enterHints are what enter does where no hint names it: in a text field it moves on to the next field, and on the
// sidebar beside a page form it moves the focus into the form.
func (m *Model) enterHints() []kittui.Hint {
	switch {
	case m.input() == kittui.InputText:
		return []kittui.Hint{{Action: actEnter, Label: kittui.TextKeyNext}}
	case m.area == areaSettings && m.set.form != nil && m.set.form.isPage() && !m.formFocused():
		return []kittui.Hint{{Action: actEnter, Label: textKeyEdit}}
	}
	return nil
}

// screenRow is the row of "This screen" for action id under the hint label, in the subsections of the Stacks list;
// false for an action the section does not list.
func screenRow(id kittui.ActionID, label, row, stacks kittui.TextID) (kittui.ActionOverviewRow, bool) {
	r := kittui.ActionOverviewRow{Action: id, Explain: labelExplainID(id, label), Section: row}
	switch {
	case slices.Contains(overviewLeftOut, id), slices.Contains(everywhereActions, id):
		return r, false
	case slices.Contains(stacksListActions, id):
		r.Section = ""
	case slices.Contains(networkActions, id):
		r.Section = sectionNetwork
	case slices.Contains(stackActions, id):
		r.Section = stacks
		return r, row == "" || stacks != ""
	case id == actToggle && row == sectionFolderRow:
		r.Explain = explainTickFolder
	}
	return r, true
}

// actsEverywhere reports whether the action id of "Everywhere" acts on the screen right now; hinted are the
// actions its hints name.
func (m *Model) actsEverywhere(id kittui.ActionID, hinted map[kittui.ActionID]bool) bool {
	switch id {
	case actHelp, kittui.ActionActions:
		// f9 and k or f4 act in every state.
		return true
	case actForceQuit:
		return m.helpFocus() != kittui.InputText // ctrl+c copies there
	case actBack:
		// A question answers esc itself.
		return m.modal == nil && m.backActs()
	case actCommand, kittui.ActionInbox:
		return m.modal == nil && m.input() != kittui.InputText
	case actSidebar:
		return m.uncovered() && m.input() == kittui.InputNavigation
	case actWork:
		return m.modal == nil && !(m.area == areaRuns && m.log.open && m.log.view.FilterOpen())
	case actSelfUpdate:
		return hinted[actQuit] && !m.clogShown()
	}
	return hinted[id]
}

// stacksSections are the subsections of the Stacks list: row for the actions of the marked row, a folder or a
// stack, and stacks for the stack actions, which act on the ticked stacks or else the marked one; stacks is empty
// on a folder row without ticks, where they act on nothing. Both are empty where the list is not shown.
func (m *Model) stacksSections() (row, stacks kittui.TextID) {
	if m.modal != nil || m.formFocused() || m.set.keyOpen || !m.stackRowsShown() {
		return "", ""
	}
	if _, ok := m.selectedFolder(); ok {
		row = sectionFolderRow
	} else if _, ok := m.list.Selected(); ok {
		row, stacks = sectionStackRow, sectionStackRow
	}
	if len(m.tickedStacks()) > 0 {
		stacks = sectionTicked
	}
	return row, stacks
}
