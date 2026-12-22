package tui

import (
	"cmp"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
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
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	// The switch belongs to the host, not to the preferences; it shows once the host service has answered.
	if m.free.known {
		fields = append(fields, m.freeSwitchField())
	}
	fields = append(fields, m.historyFields()...)
	fields = append(fields, m.metricsFields()...)
	fields = append(fields, m.displayNameFields()...)
	return m.newSettingsForm(formGeneral, textPageGeneral, append(fields, m.sudoField()))
}

// submitGeneral writes the chosen values with the rest of the preferences unchanged. It reaches no service, so
// it neither waits for nor blocks a call of the service. Nothing of the running state changes unless the
// write succeeded.
func (m *Model) submitGeneral(f *settingsForm) tea.Cmd {
	t := m.text
	if m.savePrefs == nil {
		f.problem(t.Lookup(textGeneralCannotSave), t.Lookup(textFormFix))
		return nil
	}
	v := f.form.Values()
	histArgs, cause := m.historyChange(v)
	metricsArgs, metricsCause := m.metricsChange(v)
	nameArgs, nameCause := m.displayNameChange(v)
	if cause = cmp.Or(cause, metricsCause, nameCause); cause != "" {
		f.problem(cause, t.Lookup(textFormFix))
		return nil
	}
	settings, err := m.generalSettings()
	if err != nil {
		f.problem(err.Error(), t.Lookup(textFormRetry))
		return nil
	}
	next, problems := settings.Take(m.prefs, v, t)
	if len(problems) > 0 {
		f.problems(problems...)
		return nil
	}
	oldMinutes := m.sudo.Minutes
	m.setSudoMinutes(m.takeSudoField(v))
	if err := m.savePrefs(next); err != nil {
		m.setSudoMinutes(oldMinutes)
		f.problem(t.Lookup(textGeneralSaveFailed, err.Error()), t.Lookup(textFormRetry))
		return nil
	}
	cmd := m.applyPrefs(next)
	cmd = tea.Batch(cmd, m.releaseCmd())
	var asks []func(then func())
	if c := string(v[fieldFreeCmds].Choice); c != "" && (c == freeChoiceOn) != m.free.enabled {
		asks = append(asks, func(then func()) { m.askFreeSwitch(c == freeChoiceOn, then) })
	}
	if histArgs != nil {
		asks = append(asks, func(then func()) { m.askHistory(histArgs, then) })
	}
	for _, args := range metricsArgs {
		asks = append(asks, func(then func()) { m.askMetrics(args, then) })
	}
	if nameArgs != nil {
		asks = append(asks, func(then func()) { m.askDisplayName(nameArgs, then) })
	}
	askInOrder(asks)
	return cmd
}

// askInOrder runs the questions of one save one after the other: each starts the next once it ended, however it
// ended, so that none is lost.
func askInOrder(asks []func(then func())) {
	if len(asks) > 0 {
		asks[0](func() { askInOrder(asks[1:]) })
	}
}

// applyPrefs makes saved preferences effective at once, except the start area, which only the next start reads.
func (m *Model) applyPrefs(next uiprefs.Prefs) tea.Cmd {
	var cmds []tea.Cmd
	startChanged := next.Start != m.prefs.Start
	if lang := uiprefs.Language(next.Language); lang != m.lang {
		cmds = append(cmds, m.relocalize(lang))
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
	m.set.form = m.generalForm()
	m.notice = ""
	m.result = m.text.Lookup(textGeneralSaved)
	if startChanged {
		m.result = m.text.Lookup(textGeneralSavedStart)
	}
	return tea.Batch(cmds...)
}

// listMemory is the state of a list that outlives a rebuild.
type listMemory struct {
	selected kittui.ItemID
	ticked   []kittui.ItemID
	query    string
}

func remember(l *kittui.List) listMemory {
	sel, _ := l.Selected()
	return listMemory{selected: sel, ticked: l.Ticked(), query: l.Query()}
}

// restore puts the state back once the rows are set again; what no longer exists is dropped.
func (mem listMemory) restore(l *kittui.List) {
	l.SetFilter(mem.query)
	_ = l.SetTicked(mem.ticked)
	if mem.selected != "" {
		l.Select(mem.selected)
	}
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
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	s := m.set
	old := []**kittui.List{&m.list, &m.runsList, &m.ctList, &m.propList, &m.inbox.list, &s.credList, &s.notifyList, &m.sys.userList, &m.sys.groupList,
		&m.sys.jrnl.list, &m.sys.hlog.list, &m.sys.hlog.dlist}
	fresh := []*kittui.List{stacks, runs, containers, proposals, inbox, set.credList, set.notifyList, sys.userList, sys.groupList,
		sys.jrnl.list, sys.hlog.list, sys.hlog.dlist}
	mem := make([]listMemory, len(old))
	for i, l := range old {
		mem[i] = remember(*l)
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
		mem[i].restore(l)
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
