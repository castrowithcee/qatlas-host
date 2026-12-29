package tui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// footer are the hints of the screen without the weight of the main actions, see footerHints. The way back stands only
// where it does something.
func (m *Model) footer() []kittui.Hint {
	switch {
	case m.sidebarOpen():
		return tuiparts.SidebarHints()
	case m.modal != nil && m.modal.sheet():
		return m.modalFooter()
	case m.modal != nil:
		// The keys of the screen behind a question do nothing; the question shows its own.
		return nil
	}
	common := m.navCommon([]kittui.Hint{
		{Action: actReload, Label: kittui.TextKeyReload, Priority: 5},
		{Action: actQuit, Label: kittui.TextKeyQuit, Priority: 6},
	})
	hints, covered := m.coverFooter(common)
	if !covered {
		hints = m.areaFooter(common)
	}
	if m.backActs() {
		return hints
	}
	return slices.DeleteFunc(hints, func(h kittui.Hint) bool { return h.Action == actBack })
}

// coverFooter are the hints of a view or form that takes the place of the page.
func (m *Model) coverFooter(common []kittui.Hint) (hints []kittui.Hint, covered bool) {
	back := kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}
	switch {
	case m.doctorShown():
		return m.doctorFooter(common), true
	case m.setupShown() && !m.clogShown():
		return append(m.setupHints(), common...), true
	case m.clogShown():
		if m.clog.service {
			common = append([]kittui.Hint{{Action: actLogLevel, Label: textKeyLogLevel, Priority: 2},
				{Action: actDiagnose, Label: textKeyDiagnose, Priority: 2}}, common...)
		}
		return logFooter(m.clog.view, common), true
	case m.area == areaSettings:
		return m.settingsFooter(common), true
	case m.formFocused():
		if e := m.set.form.editor; e != nil {
			return m.editorHints(e), true
		}
		return append(append(m.set.form.form.Hints(), m.set.form.checkExtraHints()...), kittui.Hint{Action: actBack, Label: textKeyCancelForm}), true
	case m.area == areaStacks && m.set.keyOpen:
		return append([]kittui.Hint{{Action: actEdit, Label: textKeySetKey, Priority: 3}, back}, common...), true
	case m.area == areaDetail && m.pick != nil:
		return append([]kittui.Hint{{Action: actEnter, Label: textKeyPick}, back}, common...), true
	case m.area == areaRuns && m.log.open:
		return logFooter(m.log.view, common), true
	}
	return nil, false
}

// areaFooter are the hints of the page itself.
func (m *Model) areaFooter(common []kittui.Hint) []kittui.Hint {
	switch m.area {
	case areaDetail:
		return m.detailFooter(common)
	case areaContainers, areaProposals, areaSoftware, areaChanges, areaInbox:
		return m.listAreaFooter(common)
	case areaRuns:
		own := append([]kittui.Hint{m.stackOnlyHint(), {Action: actServiceLog, Label: textKeySvcLog, Priority: 2}}, m.rollbackRunHints()...)
		own = append(own, m.cancelHints()...)
		return m.listFooter(m.runsList, len(m.runByID), textKeyLog, append(append(own, m.stackDetailHints()...), common...))
	case areaStacks:
		return m.stacksFooter(common)
	case areaSystem:
		return m.systemFooter(common)
	case areaSecurity, areaBackups, areaControl, areaNetwork:
		return m.ownAreaFooter(common)
	}
	return m.overviewFooter(common)
}

// logFooter are the hints of a log; while its search or filter is open, only those of the log.
func logFooter(view *heldLogView, common []kittui.Hint) []kittui.Hint {
	if view.Searching() || view.FilterOpen() {
		return view.Hints()
	}
	return append(view.Hints(), append([]kittui.Hint{saveLogHint()}, common...)...)
}
