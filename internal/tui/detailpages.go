package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The pages of the stack detail on its sub-tab line: the overview, and one page per section of the stack
// settings that is its form. A form page reads the settings each time it is entered and holds the focus
// outside its form until down or a click; the key of a page jumps to it with the focus in the form.

type detailTab string

const (
	tabOverview detailTab = "overview"
	tabRules    detailTab = "rules"
	tabBackup   detailTab = "backup"
	tabCompose  detailTab = "compose"
	tabCheck    detailTab = "check"
)

// detailTabEntry is a page of the detail: its key with the label of its hint, the read that fills its form and
// the kind of that form.
type detailTabEntry struct {
	tab   detailTab
	title kittui.TextID
	key   kittui.ActionID
	label kittui.TextID
	op    settingOp
	kind  formKind
}

var detailTabs = []detailTabEntry{
	{tab: tabOverview, title: textTabOverview, op: opNone, kind: -1},
	{tabRules, textTabRules, actEdit, textKeyUpdateRules, opStackSettings, formUpdate},
	{tabBackup, textTabBackup, actBackup, textKeyBackupForm, opStackSettingsBackup, formBackup},
	{tabCompose, textTabCompose, actCompose, textKeyComposeForm, opStackSettingsCompose, formCompose},
	{tabCheck, textTabCheck, actCheckForm, textKeyCheckForm, opStackSettingsCheck, formCheck},
}

func detailTabOf(match func(e detailTabEntry) bool) (detailTabEntry, bool) {
	if i := slices.IndexFunc(detailTabs, match); i >= 0 {
		return detailTabs[i], true
	}
	return detailTabEntry{}, false
}

// detailSections are the sections of the detail, the third level of the navigation under Stacks.
func detailSections() []kittui.NavSection {
	secs := make([]kittui.NavSection, len(detailTabs))
	for i, e := range detailTabs {
		secs[i] = kittui.NavSection{ID: kittui.NavSectionID(e.tab), Title: e.title}
	}
	return secs
}

// frameAreas are the areas of the tab line. The sections stand only while the detail is shown: the kit draws
// the section line at every sub-tab once any has sections, which would cost the other screens a row.
func (m *Model) frameAreas(set iconSet) []kittui.Area {
	as := m.filterAreas(areasWith(set))
	if n := m.openInbox(); n > 0 {
		for i := range as {
			if as[i].ID == areaOverview {
				// The kit looks a title up without arguments and shows an unknown ID as it is.
				as[i].Tabs[1].Title = kittui.TextID(m.text.Lookup(textTabProposalsCount, n))
			}
		}
	}
	if m.fwSectionsShown() {
		for i := range as {
			for j := range as[i].Tabs {
				if as[i].ID == areaSecurity && as[i].Tabs[j].ID == kittui.TabID(secFirewall) {
					as[i].Tabs[j].Sections = fwSections()
				}
			}
		}
	}
	if m.area != areaDetail {
		return as
	}
	for i := range as {
		if as[i].ID != areaDeployment {
			continue
		}
		for j := range as[i].Tabs {
			if as[i].Tabs[j].ID == kittui.TabID(areaStacks) {
				as[i].Tabs[j].Sections = detailSections()
			}
		}
	}
	return as
}

// sectionZone is the zone of the line that steps the pages of the screen: the section line in the detail, else
// the sub-tab line. A path names both as one piece, which the sub-tab zone stands for.
func (m *Model) sectionZone() kittui.FocusZone {
	if (m.area == areaDetail || m.fwSectionsShown()) && !m.pathForm() {
		return kittui.ZoneSections
	}
	return kittui.ZoneSubtabs
}

// onDetailTab says the form is the page of a sub-tab of the detail.
func (f *settingsForm) onDetailTab() bool {
	_, ok := detailTabOf(func(e detailTabEntry) bool { return e.kind == f.kind })
	return ok
}

// formTab reports whether the detail shows a page that is a form.
func (m *Model) formTab() bool { return m.detail.tab != "" && m.detail.tab != tabOverview }

// showDetailTab shows a page of the detail in place of any form or choice; a form page reads its settings anew.
func (m *Model) showDetailTab(tab detailTab) {
	m.set.form, m.pick, m.detail.tab, m.detail.read = nil, nil, tab, false
}

// activeSection is the section of the sub-tab shown; only the detail has sections.
func (m *Model) activeSection() kittui.NavSectionID {
	if m.area == areaDetail {
		return kittui.NavSectionID(m.detailTab())
	}
	if m.fwSectionsShown() {
		return m.fwActiveSection()
	}
	return ""
}

// tabClick opens the sub-tab of a click, or in the detail the section when the click was on the section line.
func (m *Model) tabClick(area kittui.AreaID, tab kittui.TabID, section kittui.NavSectionID) tea.Cmd {
	if section != "" && m.fwSectionsShown() {
		return m.selectFwSection(section)
	}
	if section != "" && m.area == areaDetail {
		return m.selectDetailTab(section)
	}
	return m.openTab(area, tab)
}

// selectDetailTab shows the page of a section and gives the focus to the section line. Unsaved changes of the
// form shown are asked about first.
func (m *Model) selectDetailTab(id kittui.NavSectionID) tea.Cmd {
	e, ok := detailTabOf(func(e detailTabEntry) bool { return kittui.NavSectionID(e.tab) == id })
	if !ok {
		return nil
	}
	return m.leaveForm(func() tea.Cmd {
		m.setZone(m.sectionZone())
		if e.tab != m.detailTab() {
			m.showDetailTab(e.tab)
		}
		return nil
	})
}

// jumpDetailTab is the key of a form page: it shows the page with the focus in its form.
func (m *Model) jumpDetailTab(tab detailTab) tea.Cmd {
	return m.leaveForm(func() tea.Cmd {
		if tab != m.detailTab() {
			m.showDetailTab(tab)
		}
		m.setZone(kittui.ZoneForm)
		return nil
	})
}

// stepDetailTab shows the page step places after the one shown, with wrap-around.
func (m *Model) stepDetailTab(step int) tea.Cmd {
	return m.selectDetailTab(kittui.StepSection(kittui.Tab{Sections: detailSections()}, kittui.NavSectionID(m.detailTab()), step))
}

// detailTab is the page of the detail shown.
func (m *Model) detailTab() detailTab {
	if m.formTab() {
		return m.detail.tab
	}
	return tabOverview
}

// detailTabKey jumps to the page of a key; handled is false for a key that is no page's. Another key of the
// detail acts on the overview only.
func (m *Model) detailTabKey(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if e, ok := detailTabOf(func(e detailTabEntry) bool { return e.key == id && e.key != "" }); ok {
		return m.jumpDetailTab(e.tab), true
	}
	return nil, m.formTab()
}

// detailTabRead reads the settings of the form page shown: on entering the page, after a save, a discard and a
// reload. A form left from before the read gives way to it. It waits for a question and for any write under way,
// and reads once until the page or a reload asks again.
func (m *Model) detailTabRead() tea.Cmd {
	e, ok := detailTabOf(func(e detailTabEntry) bool { return e.tab == m.detailTab() })
	stack, chosen := m.detailStack()
	if !ok || !m.formTab() || !chosen || m.area != areaDetail || m.detail.read || m.pick != nil ||
		m.modal != nil || m.busy() || m.settingsBusy() {
		return nil
	}
	m.set.form, m.detail.read = nil, true
	ctx := m.engineCtx(m.stackEngineOf(stack))
	return m.writeCall(e.op, stack, func(b Backend) (any, error) { return b.StackSettings(ctx, stack) })
}

// detailTabTakes says whether the read of op may open its form: the read of a form page only on that page.
func (m *Model) detailTabTakes(op settingOp) bool {
	e, ok := detailTabOf(func(e detailTabEntry) bool { return e.op == op && e.tab != tabOverview })
	return !ok || m.area == areaDetail && m.detailTab() == e.tab
}

// reloadDetailTab reads the form page again with the detail; a form with unsaved changes stays as it is.
func (m *Model) reloadDetailTab() {
	if f := m.set.form; f == nil || f.onDetailTab() && !formUnsaved(f) {
		m.detail.read = false
	}
}

// detailTabLines say why a form page shows no form: it is read, a change is under way, or the read failed.
func (m *Model) detailTabLines(width int) []string {
	text := textDetailTabFailed
	switch {
	case m.busy():
		text = textActionBusy
	case m.settingsBusy() || !m.detail.read:
		text = textDetailLoading
	}
	return []string{m.line(detailIndent, kittui.StyleHint, m.text.Lookup(text), width)}
}

// detailFooter is the key line of the detail: the keys of the overview, or on a form page the keys of the pages.
func (m *Model) detailFooter(common []kittui.Hint) []kittui.Hint {
	if _, ok := m.rows[m.chosen]; !ok {
		return common
	}
	var own []kittui.Hint
	if m.stepsPages() {
		own = append(own, kittui.Hint{Action: actLeft, Label: textKeyPrevPage, Priority: 3},
			kittui.Hint{Action: actRight, Label: textKeyNextPage, Priority: 3})
	}
	if m.formTab() {
		for _, e := range detailTabs[1:] {
			own = append(own, kittui.Hint{Action: e.key, Label: e.label, Priority: 3})
		}
		return append(append(own, kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}), common...)
	}
	return append(append(append(append(own, m.detailHints()...), m.noteHints()...), common...), scrollHints()...)
}
