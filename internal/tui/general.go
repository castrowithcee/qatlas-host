package tui

import (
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

// deviceSections are the sections of the preferences of this device, which take effect at once: those of the kit, with the
// fields only qhost has.
func (m *Model) deviceSections() ([]kittui.SettingsSection, error) {
	p := m.prefs
	if p.Theme == "" {
		p.Theme = m.theme
	}
	settings, err := m.generalSettings()
	if err != nil {
		return nil, err
	}
	// The sidebar is the only navigation, so there is nothing to choose.
	sections, err := tuiparts.DeviceSections(settings, p, m.tips, func(id kittui.FieldID) bool { return id != uiprefs.FieldNavigation }, m.applyGeneral)
	for i := range sections {
		if sections[i].ID == uiprefs.SectionGeneral {
			sections[i].Fields = append(sections[i].Fields, m.sudoField())
		}
	}
	return sections, err
}

// applyGeneral checks, saves and puts in force one confirmed change of these preferences. It reaches no service, so it
// neither waits for nor blocks a call of the service. Nothing of the running state changes unless the write
// succeeded.
func (m *Model) applyGeneral(id kittui.FieldID, v kittui.FormValue) (problems []kittui.FormProblem) {
	t := m.text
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
	m.set.pane.cmds = append(m.set.pane.cmds, m.applyPrefs(next), m.releaseCmd())
	return nil
}

// applyPrefs makes saved preferences effective at once, except the start area, which only the next start reads.
func (m *Model) applyPrefs(next uiprefs.Prefs) tea.Cmd {
	var cmds []tea.Cmd
	startChanged := next.Start != m.prefs.Start
	if lang := uiprefs.Language(next.Language); lang != m.lang {
		cmds = append(cmds, m.relocalize(lang))
		m.relocalizePane()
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
	old := []**kittui.List{&m.list, &m.runsList, &m.ctList, &m.propList, &m.inbox.list, &s.credList, &s.notifyList.List, &s.hostChannels.List, &s.storeList, &m.sys.userList, &m.sys.groupList,
		&m.sys.jrnl.list, &m.sys.hlog.list, &m.sys.hlog.dlist}
	fresh := []*kittui.List{stacks, runs, containers, proposals, inbox, set.credList, set.notifyList.List, set.hostChannels.List, set.storeList, sys.userList, sys.groupList,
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
	m.refillSettings()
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
	for i, l := range fresh {
		mem[i].Restore(l)
	}
	m.setZone(m.zone)
	return m.relocalizeLogs()
}

// refillSettings fills the lists of the settings from what was read.
func (m *Model) refillSettings() {
	s := m.set
	m.setCredentials(s.credRead)
	m.setChannels(&s.notifyList, s.notifyList.read)
	m.setChannels(&s.hostChannels, s.hostChannels.read)
	m.setStores(s.stores)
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
