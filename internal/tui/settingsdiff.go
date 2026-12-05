package tui

import (
	"encoding/json"
	"net/url"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// riskyChanges are the values of the update rules that a change to makes the stack act on its own or sooner; the
// confirmation marks them. The keys are the paths the comparison names, the values what the field is set to
// (JSON text).
var riskyChanges = map[string]string{
	"update.mode":    `"automatic"`,
	"update.ceiling": `"major"`,
	"update.major":   `"direct"`,
	"update.observe": `0`,
}

// stackSettings is what a form of a stack's settings is about: the stack, and the settings it opened with, whose
// confirmation lists what differs.
type stackSettings struct {
	stack  string
	before control.StackSettings
	// backupDefault is the default a backup form was filled with.
	backupDefault string
}

// settingsOf are the settings a read gave; a stack without any has the empty ones.
func settingsOf(res control.StackSettingsResult) control.StackSettings {
	if res.Settings == nil {
		return control.StackSettings{Version: control.StackSettingsVersion}
	}
	return *res.Settings
}

// shownJSON is a document of what a form shows, as the settings file names it. Unlike the settings to send it holds
// every value the form shows, a default included, so that the old value of a field is the one the form showed.
// Empty values are left out, so that a list or map has no value of its own.
func shownJSON(doc any) []byte {
	out, _ := json.Marshal(doc)
	return out
}

// maskedChange says that a value holds what must not be shown: a probe address with credentials or a query, a probe path with a query.
func maskedChange(c approval.Change) bool {
	if c.Path == "check.http.path" {
		return strings.Contains(c.Before, "?") || strings.Contains(c.After, "?")
	}
	if c.Path != "check.http.url" {
		return false
	}
	for _, side := range []string{c.Before, c.After} {
		var s string
		if json.Unmarshal([]byte(side), &s) != nil {
			continue
		}
		if u, err := url.Parse(s); err != nil || u.User != nil || u.RawQuery != "" || strings.Contains(s, "@") {
			return true
		}
	}
	return false
}

// settingsChangeLines are the lines of the confirmation for the changes, each with the old and the new value; a
// risky one is marked. risky is true when there is one.
func (m *Model) settingsChangeLines(changes []approval.Change) (lines []kittui.DialogLine, risky bool) {
	t := m.text
	none := t.Lookup(textModeNone)
	side := func(s string) string {
		if s == "" {
			return none
		}
		return s
	}
	for _, c := range changes {
		line := kittui.DialogLine{Text: t.Lookup(textChangeLine, c.Path, side(c.Before), side(c.After))}
		if maskedChange(c) {
			line.Text = t.Lookup(textChangeMasked, c.Path)
		}
		if want, ok := riskyChanges[c.Path]; ok && c.After == want {
			line.Prefix, line.Style, risky = "! ", kittui.StyleWarn, true
		}
		lines = append(lines, line)
	}
	return lines, risky
}

// askSettingsChange asks for the confirmation of a form's save. It lists only what differs from what the form
// showed when it opened: was and now are the shown values of the opening and of the save, as the form's
// documents (see shownJSON), and edit makes the settings to send. A save that changes nothing is refused at the
// form.
func (m *Model) askSettingsChange(f *settingsForm, title kittui.TextID, question, consequence string, was, now any, edit settingsEdit) {
	changes, err := approval.Diff(shownJSON(was), shownJSON(now))
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	if len(changes) == 0 {
		f.problem(m.text.Lookup(textProblemSettingsSame), m.text.Lookup(textFormFix))
		return
	}
	lines, risky := m.settingsChangeLines(changes)
	m.askSettingsSet(title, question, consequence, lines, risky, f.stack, edit)
}

// askLines is ask with detail lines of their own style.
func (m *Model) askLines(title kittui.TextID, question, consequence string, lines []kittui.DialogLine, destructive bool, yes func() tea.Cmd) {
	if m.settingsBusy() {
		m.warn(m.text.Lookup(textActionBusy))
		return
	}
	spec := kittui.DialogSpec{Title: title, Question: question, Consequence: consequence, Details: lines,
		Answers: []kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}},
		Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}}
	if destructive {
		spec.Danger, spec.Irreversible = actYes, true
	}
	dialog, err := newDialog(spec, m.pageKeys(), m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(title), dialog: dialog, yes: yes}
}
