package tui

import (
	"cmp"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Settings > Host holds what applies to the whole host, not to this device: the display name, the switch for
// proposals of free commands, the usage history and the container metrics of the deploy services. Saving asks one
// question per change and runs each through sudo. The page is missing while no service answers.

// The sections of the Host form.
const (
	sectionHostName      kittui.SectionID = "name"
	sectionHostProposals kittui.SectionID = "proposals"
	sectionHostHistory   kittui.SectionID = "history"
	sectionHostMetrics   kittui.SectionID = "metrics"
)

// hasHostSettings says whether a service answered with a setting of the host. The display name comes from a file and
// does not count, so the page is missing while no service can be reached.
func (m *Model) hasHostSettings() bool {
	f := m.free
	return f.known || f.hist.known || f.hist.broken != "" || len(f.metrics) > 0
}

// hostForm is the form of the Host page, nil while there is no setting of the host.
func (m *Model) hostForm() *settingsForm {
	var sections []kittui.FormSection
	var fields []kittui.FormField
	add := func(id kittui.SectionID, title kittui.TextID, own ...kittui.FormField) {
		if len(own) == 0 {
			return
		}
		sections = append(sections, kittui.FormSection{ID: id, Title: title})
		for _, f := range own {
			f.Section = id
			fields = append(fields, f)
		}
	}
	add(sectionHostName, textSectionHostName, m.displayNameFields()...)
	// The switch shows once the host service has answered.
	if m.free.known {
		add(sectionHostProposals, textSectionHostProposals, m.freeSwitchField())
	}
	add(sectionHostHistory, textSectionHostHistory, m.historyFields()...)
	add(sectionHostMetrics, textSectionHostMetrics, m.metricsFields()...)
	if len(fields) == 0 {
		return nil
	}
	return m.newSectionForm(formHost, textPageHostSettings, sections, fields)
}

// openOwnPage gives the page General or Host its form where it has none yet.
func (m *Model) openOwnPage() tea.Cmd {
	if m.set.form != nil {
		return nil
	}
	if m.set.page == pageHost {
		return m.openForm(m.hostForm())
	}
	return m.openForm(m.generalForm())
}

// submitOwnSettings saves General or Host.
func (m *Model) submitOwnSettings(f *settingsForm) tea.Cmd {
	if f.kind == formHost {
		return m.submitHost(f)
	}
	return m.submitGeneral(f)
}

// submitHost asks for every changed setting, one question after the other. The form counts as saved while the
// questions are open and shows what the host holds once the last one ended, so a declined change does not stand.
func (m *Model) submitHost(f *settingsForm) tea.Cmd {
	t := m.text
	v := f.form.Values()
	histArgs, cause := m.historyChange(v)
	metricsArgs, metricsCause := m.metricsChange(v)
	nameArgs, nameCause := m.displayNameChange(v)
	if cause = cmp.Or(cause, metricsCause, nameCause); cause != "" {
		f.problem(cause, t.Lookup(textFormFix))
		return nil
	}
	// A question is refused while a write is under way; the form then keeps its changes.
	if m.settingsBusy() {
		m.info(t.Lookup(textActionBusy))
		return nil
	}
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
	f.form.MarkSaved()
	askInOrder(append(asks, func(func()) { m.refreshHost() }))
	return nil
}

// askInOrder runs the questions of one save one after the other: each starts the next once it ended, however it
// ended, so that none is lost.
func askInOrder(asks []func(then func())) {
	if len(asks) > 0 {
		asks[0](func() { askInOrder(asks[1:]) })
	}
}

// refreshHost takes what was read into the Host page: a form without unsaved changes is built again with the focus
// where it was, and a page that lost all its settings gives way to General.
func (m *Model) refreshHost() {
	if m.set.page != pageHost {
		return
	}
	f := m.set.form
	if f != nil && f.form.Changed() {
		return
	}
	if !m.hasHostSettings() {
		m.set.page, m.set.form = pageGeneral, nil
		if m.area == areaSettings {
			m.openForm(m.generalForm())
		}
		return
	}
	next := m.hostForm()
	if next != nil && f != nil {
		next.form.Focus(f.form.Focused())
	}
	m.set.form = next
}
