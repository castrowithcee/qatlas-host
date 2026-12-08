package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// formLogsFilter is the form of the filter of the full view on the page Logs.
const formLogsFilter formKind = formAutoUpdates + 1

// The actions of the full view: the next and the previous page of entries.
const (
	actLogsNext kittui.ActionID = "logsnext"
	actLogsPrev kittui.ActionID = "logsprev"
)

// logsKeys are the actions of the page Logs. n belongs to the standard action new, so the next page takes N.
func logsKeys() []kittui.Action {
	return []kittui.Action{act(actLogsNext, kittui.LevelLetter, textKeyNextPage, "N"),
		act(actLogsPrev, kittui.LevelLetter, textKeyPrevPage, "p")}
}

// logsLevelChoices are the choices of the severity, by the value of --level; empty shows every entry.
var logsLevelChoices = map[string]kittui.TextID{"": textLogsAll, "error": textLogsLevelError, "warning": textLogsLevelWarning,
	"notice": textLogsLevelNotice, "info": textLogsLevelInfo}

// logsLevelAll is the choice ID of no limit of the severity; a choice needs an ID.
const logsLevelAll = "all"

// logsAction is the action of a key on the page Logs; nil for a key that is none there or does nothing now.
func (m *Model) logsAction(id kittui.ActionID) func() tea.Cmd {
	for _, b := range m.logsBarActions() {
		if b.Action != id {
			continue
		}
		switch id {
		case actStackOnly:
			return m.openLogsFilter
		case actLogsNext:
			return func() tea.Cmd { return m.stepLogsPage(1) }
		case actLogsPrev:
			return func() tea.Cmd { return m.stepLogsPage(-1) }
		}
	}
	return nil
}

// logsOpen is enter on the summary: the full view of the marked service, in the period of the summary.
func (m *Model) logsOpen() tea.Cmd {
	g, ok := m.selectedLogsGroup()
	if !ok {
		return nil
	}
	f := m.sys.logs.filter
	f.service, f.level, f.text = g.Service, "", ""
	return m.openLogsFull(f)
}

// logsBack is esc in the content of the page: it clears the search of the full view first, then leads back to the
// summary. false where it does neither.
func (m *Model) logsBack(msg tea.KeyPressMsg) bool {
	p := &m.sys.logs
	if !p.showFull {
		return false
	}
	if l := p.shown(); l != nil {
		if _, handled := l.Update(msg); handled {
			return true
		}
	}
	p.showFull = false
	return true
}

// openLogsFilter opens the form of the filter with the values in force.
func (m *Model) openLogsFilter() tea.Cmd {
	f := m.sys.logs.filter
	level := f.level
	if level == "" {
		level = logsLevelAll
	}
	var levels []kittui.Choice
	for _, id := range []string{logsLevelAll, "error", "warning", "notice", "info"} {
		label := logsLevelChoices[id]
		if id == logsLevelAll {
			label = logsLevelChoices[""]
		}
		levels = append(levels, choice(id, label))
	}
	form := m.newSettingsForm(formLogsFilter, textTitleLogsFilter, []kittui.FormField{
		textField("service", textFieldLogsService, textHintLogsService, f.service),
		choiceField("level", textFieldLogsLevel, textHintLogsLevel, levels, level),
		textField("since", textFieldLogsSince, textHintLogsSince, f.since),
		textField("until", textFieldLogsUntil, textHintLogsUntil, f.until),
		textField("text", textFieldLogsText, textHintLogsText, f.text),
	})
	if form == nil {
		return nil
	}
	form.form.SetLead(textLeadLogsFilter)
	return m.openForm(form)
}

// submitLogsFilter takes the filter and reads the first page of the full view with it.
func (m *Model) submitLogsFilter(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	var problems []kittui.FormProblem
	for _, id := range []string{"since", "until"} {
		if !validLogTime(text(id)) {
			problems = append(problems, m.bad(id, textLogsBadTime, text(id)))
		}
	}
	if len(problems) > 0 {
		f.problems(problems...)
		return nil
	}
	level := string(v["level"].Choice)
	if level == logsLevelAll {
		level = ""
	}
	m.dropForm()
	return m.openLogsFull(logsFilter{service: text("service"), level: level, since: text("since"), until: text("until"), text: text("text")})
}

// validLogTime reports whether qhost logs takes v as --since or --until: empty, a duration back from now or an RFC
// 3339 time.
func validLogTime(v string) bool {
	if v == "" {
		return true
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d >= 0
	}
	_, err := time.Parse(time.RFC3339Nano, v)
	return err == nil
}
