package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// generalSettings are the preferences every tool on the kit offers, with their fields and texts from the kit.
func (m *Model) generalSettings() (uiprefs.Settings, error) {
	schema, err := PrefsSchema()
	return uiprefs.Settings{Schema: schema, Areas: areas(), Editor: true}, err
}

// generalForm is the form of the General page: the common fields of the kit, then those only qhost has.
func (m *Model) generalForm() *settingsForm {
	p := m.prefs
	if p.Theme == "" {
		p.Theme = m.theme
	}
	settings, err := m.generalSettings()
	var fields []kittui.FormField
	if err == nil {
		fields, err = settings.Fields(p)
	}
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	// The sidebar is the only navigation, so there is nothing to choose.
	fields = slices.DeleteFunc(fields, func(f kittui.FormField) bool { return f.ID == uiprefs.FieldNavigation })
	fields = append(fields, m.sudoField())
	after := slices.IndexFunc(fields, func(f kittui.FormField) bool { return f.ID == uiprefs.FieldRightClick })
	fields = slices.Insert(fields, after+1, m.tips.Field())
	for i := range fields {
		fields[i].Section = generalSection(fields[i].ID)
	}
	return m.newSectionForm(formGeneral, textPageGeneral, []kittui.FormSection{
		{ID: sectionLook, Title: textSectionLook},
		{ID: sectionControls, Title: textSectionControls},
		{ID: sectionUpkeep, Title: textSectionUpkeep},
	}, fields)
}

// The sections of the General form.
const (
	sectionLook     kittui.SectionID = "look"
	sectionControls kittui.SectionID = "controls"
	sectionUpkeep   kittui.SectionID = "upkeep"
)

// generalSection is the section a field of General stands in; a field not named here belongs to the controls.
func generalSection(id kittui.FieldID) kittui.SectionID {
	switch id {
	case uiprefs.FieldTheme, uiprefs.FieldLanguage, uiprefs.FieldIcons, uiprefs.FieldUsageLine, uiprefs.FieldStatusBar, uiprefs.FieldFooter:
		return sectionLook
	case uiprefs.FieldReleaseCheck, fieldSudoForget:
		return sectionUpkeep
	}
	return sectionControls
}

// instantState is what a change of General, which takes effect at once, leaves behind for the interface.
type instantState struct {
	// cmds are the commands of the changes; Update runs them.
	cmds []tea.Cmd
	// refused says a change was not taken, with its reason at the field.
	refused bool
}

// instantCmd hands out the commands of the changes of General since the last call.
func (m *Model) instantCmd() tea.Cmd {
	cmds := m.set.instant.cmds
	m.set.instant.cmds = nil
	return tea.Batch(cmds...)
}

// applyGeneral checks, saves and puts in force one confirmed change of General. It reaches no service, so it
// neither waits for nor blocks a call of the service. Nothing of the running state changes unless the write
// succeeded.
func (m *Model) applyGeneral(id kittui.FieldID, v kittui.FormValue) (problems []kittui.FormProblem) {
	t := m.text
	defer func() { m.set.instant.refused = m.set.instant.refused || len(problems) > 0 }()
	refuse := func(cause, next string) []kittui.FormProblem {
		return []kittui.FormProblem{{Field: id, Cause: cause, NextStep: next}}
	}
	if m.savePrefs == nil {
		return refuse(t.Lookup(textGeneralCannotSave), t.Lookup(textFormFix))
	}
	settings, err := m.generalSettings()
	if err != nil {
		return refuse(err.Error(), t.Lookup(textFormRetry))
	}
	base := m.prefs
	if base.Theme == "" {
		base.Theme = m.theme
	}
	next, problems := settings.TakeOne(base, id, v, t)
	if len(problems) > 0 {
		return problems
	}
	oldMinutes := m.sudo.Minutes
	m.setSudoMinutes(m.takeSudoField(map[kittui.FieldID]kittui.FormValue{id: v}))
	oldTips := m.tips.Off
	m.tips.Change(m.tips.Take(id, v))
	if err := m.savePrefs(next); err != nil {
		m.setSudoMinutes(oldMinutes)
		m.tips.Change(oldTips)
		return refuse(t.Lookup(textGeneralSaveFailed, err.Error()), t.Lookup(textFormRetry))
	}
	m.set.instant.cmds = append(m.set.instant.cmds, m.applyPrefs(next), m.releaseCmd())
	return nil
}

// confirmGeneral hands General a text still typed into a field, as leaving the form does; false when it was
// refused and the form shows why.
func (m *Model) confirmGeneral() bool {
	f := m.set.form
	if f == nil || f.kind != formGeneral {
		return true
	}
	m.set.instant.refused = false
	f.form.SetFocused(false)
	f.form.SetFocused(true)
	return !m.set.instant.refused
}

// leaveLabel is what back does on the form: General has nothing left to discard.
func (f *settingsForm) leaveLabel() kittui.TextID {
	if f.kind == formGeneral {
		return kittui.TextKeyBack
	}
	return textKeyCancelForm
}

// applyPrefs makes saved preferences effective at once, except the start area, which only the next start reads.
func (m *Model) applyPrefs(next uiprefs.Prefs) tea.Cmd {
	var cmds []tea.Cmd
	startChanged := next.Start != m.prefs.Start
	if lang := uiprefs.Language(next.Language); lang != m.lang {
		cmds = append(cmds, m.relocalize(lang))
		if f := m.set.form; f != nil && f.kind == formGeneral {
			f.form.SetTranslator(m.text)
		}
	}
	if next.Theme != m.theme {
		m.theme = next.Theme
		m.restyle()
		if m.themes.AsksTerminalColors(m.theme, m.profile) {
			cmds = append(cmds, tea.RequestForegroundColor, tea.RequestBackgroundColor)
		}
	}
	m.mouseOn = next.MouseEnabled
	m.prefs = next
	cmds = append(cmds, m.usageCmd())
	if startChanged {
		m.done(m.text.Lookup(textGeneralSavedStart))
	}
	return tea.Batch(cmds...)
}

// relocalize switches the interface to lang. Every component that holds the translator is built again and
// filled from what was read before, keeping cursor, ticks and filter of the lists. The returned command reads
// again what cannot be rebuilt from memory.
func (m *Model) relocalize(lang i18n.Lang) tea.Cmd {
	text, err := translator(lang, m.charset, m.keys)
	var set *settingsState
	var stacks, runs, containers, proposals, inbox *kittui.List
	if err == nil {
		set, err = newSettings(m.keys, text)
	}
	if err == nil {
		stacks, err = m.newStackList(text)
	}
	if err == nil {
		runs, err = m.newRunsList(text)
	}
	if err == nil {
		containers, err = m.newContainerList(text)
	}
	if err == nil {
		proposals, inbox, err = m.newProposalLists(text)
	}
	var sys *systemState
	if err == nil {
		sys, err = newSystem(m.keys, text)
	}
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	s := m.set
	old := []**kittui.List{&m.list, &m.runsList, &m.ctList, &m.propList, &m.inbox.list, &s.credList, &s.notifyList, &m.sys.userList, &m.sys.groupList,
		&m.sys.jrnl.list, &m.sys.hlog.list, &m.sys.hlog.dlist}
	fresh := []*kittui.List{stacks, runs, containers, proposals, inbox, set.credList, set.notifyList, sys.userList, sys.groupList,
		sys.jrnl.list, sys.hlog.list, sys.hlog.dlist}
	mem := make([]tuiparts.ListMemory, len(old))
	for i, l := range old {
		mem[i] = tuiparts.Remember(*l)
		*l = fresh[i]
	}
	m.lang, m.text = lang, text
	// The lists of the sections hold the old translator; they are built again from what was read.
	m.secs, m.secLists, m.baseList = nil, nil, nil
	m.ct.secs, m.ct.lists, m.ct.base = nil, nil, nil
	m.refillLists()
	m.setCredentials(s.credRead)
	m.setChannels(s.notifyRead)
	if m.sys.loaded {
		m.fillSystem()
	}
	if m.sys.jrnl.read {
		m.fillJournal()
	}
	if m.sys.hlog.read {
		m.fillHostLog()
	}
	for e, d := range m.sys.hlog.dep {
		if d.read {
			m.fillDeployLog(e)
		}
	}
	// The choice of a change holds its rows only inside its list; e opens it again.
	m.sys.changes = nil
	for i, l := range fresh {
		mem[i].Restore(l)
	}
	// A picker keeps its rows only inside its list; the detail opens it again.
	m.pick = nil
	m.setZone(m.zone)
	return m.relocalizeLogs()
}

// relocalizeLogs builds the open log views and the lists of Monitoring > Logs again. A run log is filled from the
// text it holds; a container log is read again from the service, as the view alone holds its lines.
func (m *Model) relocalizeLogs() tea.Cmd {
	m.fillLogs()
	m.fillResources()
	if l := &m.log; l.open && l.view != nil {
		if view, err := m.newLogView(l.view.Filter()); err == nil {
			l.view = view
			m.appendLog(l.consumed)
		}
	}
	l := &m.clog
	if !l.open || l.view == nil {
		return nil
	}
	view, err := m.newLogView(l.view.Filter())
	if err != nil {
		m.closeContainerLog()
		return nil
	}
	*l = containerLog{open: true, area: l.area, name: l.name, stack: l.stack, engine: l.engine, service: l.service, level: l.level, view: view, gen: l.gen + 1}
	return m.readContainerLog()
}
