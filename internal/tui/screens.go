package tui

import (
	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The help screen IDs name a screen for the pages of tuidocs, the most specific first: a dialog or form
// "title:<TextID>", the confirmation of a stack action "action:<action ID>", a state "<area>[/<tab>]/<state>",
// a tab "<area>/<tab>" and an area "<area>", the area of the sidebar or the stack detail.

// titleScreen is the screen ID of a dialog or form under the title text id.
func titleScreen(id kittui.TextID) string { return "title:" + string(id) }

// screen is the screen ID of the confirmation, preview and result of a stack or container action.
func (k actionKind) screen() string {
	for id, kind := range actionKinds {
		if kind == k {
			return "action:" + string(id)
		}
	}
	return ""
}

// helpScreens are the screen IDs of what the interface shows, the most specific first. It mirrors the branches
// of footer, so the help opened from a screen shows the page of the keys the screen offers.
func (m *Model) helpScreens() []string {
	var ids []string
	if m.msgs.window != nil {
		ids = append(ids, tuiparts.MessagesScreen)
	}
	if m.doctorShown() {
		ids = append(ids, kitview.ScreenID)
	}
	if m.modal != nil && m.modal.screen != "" {
		ids = append(ids, m.modal.screen)
	}
	if m.set.pane.open {
		return append(ids, m.paneScreens()...)
	}
	// An open list editor is a screen of its own over its form.
	if m.formShown() && m.set.form.editor != nil {
		ids = append(ids, titleScreen(m.set.form.editor.spec.title))
	}
	// The form of a tab page is the page itself, not a form of its own.
	if m.formShown() && !m.set.form.tabPage() {
		ids = append(ids, titleScreen(m.set.form.title))
	}
	area, base := string(m.tabArea()), m.page()
	if m.area == areaDetail {
		area = string(areaDetail)
	}
	if state := m.helpState(); state != "" {
		ids = append(ids, base+"/"+state)
	}
	if base != area {
		ids = append(ids, base)
	}
	return append(ids, area)
}

// helpState is the state of the area or tab that covers its list or page; empty where there is none.
func (m *Model) helpState() string {
	switch {
	case m.setupShown() && !m.clogShown():
		return "setup"
	case m.clogShown():
		return "clog"
	}
	switch {
	case m.area == areaStacks, m.area == areaChanges, m.area == areaControl:
		return m.listState()
	case m.area == areaSystem:
		return m.systemState()
	case m.area == areaDetail && m.pick != nil:
		return "pick"
	case m.bansShown():
		return "bans"
	case m.area == areaContainers && m.ctState() != "":
		return m.ctState()
	case m.proposalsPage() && m.pv.open:
		return m.proposalState()
	case m.area == areaRuns && m.log.open:
		return "log"
	}
	return m.guideHelpState()
}

// stacksState is the state of Stacks or of Changes.
func (m *Model) stacksState() string {
	switch {
	case m.shownProgress() != nil, m.shownRollout() != nil:
		return "progress"
	case m.set.keyOpen:
		return "key"
	case m.shownChanges() != nil:
		return "changes"
	case m.shownHistory() != nil:
		return "history"
	case m.shownHeld() != nil:
		return "held"
	case m.shownStackFiles() != nil:
		return filesState(m.shownStackFiles())
	}
	return ""
}

// listState is the state of the areas whose list other pages cover.
func (m *Model) listState() string {
	if m.area == areaControl {
		return m.ctl.HelpState()
	}
	return m.stacksState()
}

// filesState is "preview" while a file is open and empty while the browser lists a folder.
func filesState(v *fileView) string {
	if v.preview != nil {
		return "preview"
	}
	return ""
}

func (m *Model) systemState() string {
	s := m.sys
	switch {
	case s.changes != nil:
		return "pick"
	case s.page == pageStations && s.stn.open != nil:
		return "permissions"
	case s.page == pageFolders && s.loaded && s.fold.asked != "":
		return "rights"
	case s.page == pageFolders && s.loaded:
		return filesState(m.hostFiles())
	}
	return ""
}
