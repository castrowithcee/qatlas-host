package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
)

// The actions on the marked finding: F fixes it, a accepts it with a reason, x withdraws the acceptance. Each ends in
// the question of a root action that shows the exact command, as every change of the host does. A fix that needs a
// reason of the person, such as why a port is open, and an acceptance open a form for it first.

// formAssessReason is the form of a reason of the Assessment page.
const formAssessReason formKind = formFwReason + 1

const (
	actAssessFix    kittui.ActionID = "assessfix"
	actAssessAccept kittui.ActionID = "assessaccept"
)

// assessKeys are the own actions of the page: F for fix, a for accept; f belongs to the filter of every list.
func assessKeys() []kittui.Action {
	return []kittui.Action{act(actAssessFix, kittui.LevelLetter, textKeyAsFix, "F"), act(actAssessAccept, kittui.LevelLetter, textKeyAsAccept, "a")}
}

// assessForm is what a reason form of the page is about: the finding, and whether it accepts it or fixes it.
type assessForm struct {
	id, subject string
	fix         []string // the fix action and its arguments; empty for an acceptance
}

const fieldAsReason = "reason"

// assessHints are the keys of the actions that apply to the marked finding.
func (m *Model) assessHints() []kittui.Hint {
	var out []kittui.Hint
	if m.sec.as.bans.known {
		out = append(out, kittui.Hint{Action: actShowBans, Label: textKeyShowBans, Priority: 3})
	}
	f, ok := m.selectedFinding()
	if !ok {
		return out
	}
	if f.Accepted != nil {
		return append(out, kittui.Hint{Action: actRemove, Label: textKeyAsWithdraw, Priority: 3})
	}
	if f.Fix != nil {
		out = append(out, kittui.Hint{Action: actAssessFix, Label: textKeyAsFix, Priority: 3})
	}
	return append(out, kittui.Hint{Action: actAssessAccept, Label: textKeyAsAccept, Priority: 3})
}

func (m *Model) assessBarActions() []kittui.BarAction {
	var out []kittui.BarAction
	for _, h := range m.assessHints() {
		out = append(out, barButton(h.Action, h.Label))
	}
	return out
}

// assessAction is the action of a key on the page; nil for a key that is none there or does not apply to the marked row.
func (m *Model) assessAction(id kittui.ActionID) func() tea.Cmd {
	if !slices.ContainsFunc(m.assessHints(), func(h kittui.Hint) bool { return h.Action == id }) {
		return nil
	}
	f, _ := m.selectedFinding()
	switch id {
	case actShowBans:
		return m.showBansList
	case actAssessFix:
		if f.Fix.Input == "reason" {
			return func() tea.Cmd {
				return m.openForm(m.assessReasonForm(f.ID, m.findingSubject(f), append([]string{f.Fix.Action}, f.Fix.Args...)))
			}
		}
		return func() tea.Cmd { return m.askAssessFix(f) }
	case actAssessAccept:
		return func() tea.Cmd { return m.openForm(m.assessReasonForm(f.ID, m.findingSubject(f), nil)) }
	}
	return func() tea.Cmd {
		m.askHost(hostAsk{id: hostchange.ActionSecurityUnaccept, args: []string{f.ID}, then: m.assessDone,
			question: m.text.Lookup(textAskAsWithdraw, m.findingSubject(f))}, nil)
		return nil
	}
}

// askAssessFix asks to apply the fix of a finding. The question names the finding and why it matters; the dialog
// shows the exact command.
func (m *Model) askAssessFix(f assess.Finding) tea.Cmd {
	t := m.text
	a := hostAsk{id: f.Fix.Action, args: f.Fix.Args, then: m.assessDone, danger: f.Fix.Action == hostchange.ActionHostReboot,
		question: t.Lookup(textAskAsFix, m.findingSubject(f)), lead: []kittui.DialogLine{{Text: m.findingWhy(f), Style: kittui.StyleHint}}}
	if a.danger {
		a.final = t.Lookup(textHostRebootFinal)
	}
	m.askHost(a, nil)
	return nil
}

func (m *Model) assessReasonForm(id, subject string, fix []string) *settingsForm {
	title, lead := textTitleAsAccept, textLeadAsAccept
	if len(fix) > 0 {
		title, lead = textTitleAsReason, textLeadAsReason
	}
	f := m.newSettingsForm(formAssessReason, title, []kittui.FormField{textField(fieldAsReason, textFieldAsReason, textHintAsReason, "")})
	if f != nil {
		f.as, f.titleArg = &assessForm{id: id, subject: subject, fix: fix}, subject
		f.form.SetLead(lead)
	}
	return f
}

// submitAssessReason turns the reason into the question of the root action; the action checks the reason, and its
// refusal belongs to the field.
func (m *Model) submitAssessReason(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, c := m.text, f.as
	reason := strings.TrimSpace(v[fieldAsReason].Text)
	a := hostAsk{id: hostchange.ActionSecurityAccept, args: []string{c.id, reason}, then: m.assessDone,
		question: t.Lookup(textAskAsAccept, c.subject, reason)}
	if len(c.fix) > 0 {
		a = hostAsk{id: c.fix[0], args: append(slices.Clone(c.fix[1:]), reason), then: m.assessDone,
			question: t.Lookup(textAskAsReason, c.subject, reason)}
	}
	if _, refusal := m.planHost(a); refusal != "" {
		f.problems(kittui.FormProblem{Field: fieldAsReason, Cause: refusal, NextStep: t.Lookup(textFormFix)})
		return nil
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
