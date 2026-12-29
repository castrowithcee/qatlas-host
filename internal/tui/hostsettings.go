package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Settings > Host holds what applies to the whole host, not to this device: the display name, the switch for
// proposals of free commands, the usage history and the container metrics of the deploy services. Saving asks one
// question per change and runs each through sudo. The section is missing while no service answers.

// hasHostSettings says whether a service answered with a setting of the host. The display name comes from a file and
// does not count, so the section is missing while no service can be reached.
func (m *Model) hasHostSettings() bool {
	f := m.free
	return f.known || f.hist.known || f.hist.broken != "" || len(f.metrics) > 0
}

// hostFields are the fields of the section.
func (m *Model) hostFields() []kittui.FormField {
	fields := m.displayNameFields()
	// The switch shows once the host service has answered.
	if m.free.known {
		fields = append(fields, m.freeSwitchField())
	}
	return append(append(fields, m.historyFields()...), m.metricsFields()...)
}

// hostChanges are the changes of the section, one question for each setting.
func (m *Model) hostChanges(v fieldValues) (changes []paneChange, problems []kittui.FormProblem) {
	if c := string(v[fieldFreeCmds].Choice); m.free.known && c != "" && (c == freeChoiceOn) != m.free.enabled {
		changes = append(changes, paneChange{fields: []kittui.FieldID{fieldFreeCmds}, ask: func(then func()) { m.askFreeSwitch(c == freeChoiceOn, then) }})
	}
	add := func(c []paneChange, bad ...kittui.FormProblem) {
		changes, problems = append(changes, c...), append(problems, bad...)
	}
	history, bad := m.historyChange(v)
	add(history, bad...)
	metrics, bad := m.metricsChange(v)
	add(metrics, bad...)
	name, bad := m.displayNameChange(v)
	add(name, bad...)
	return changes, problems
}
