package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	textDetailRecurring   kittui.TextID = "detail.recurring"
	textRecurringLine     kittui.TextID = "recurring.line"
	textRecurringLatest   kittui.TextID = "recurring.latest"
	textRecurringCause    kittui.TextID = "recurring.cause"
	textRecurringMessages kittui.TextID = "recurring.messages"

	// shownRecurring is how many of the last failures of a container the stack detail names.
	shownRecurring = 3
)

func recurringEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailRecurring:   "Pattern",
		textRecurringLine:     "%s fails again and again around %s",
		textRecurringLatest:   "%d failures in 7 days, latest %s",
		textRecurringCause:    "Often a scheduled job inside the container is the cause.",
		textRecurringMessages: "Single failures are reported together every 7 days.",
	}
}

func recurringGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailRecurring:   "Muster",
		textRecurringLine:     "%s fällt immer wieder gegen %s Uhr aus",
		textRecurringLatest:   "%d Ausfälle in 7 Tagen, zuletzt %s",
		textRecurringCause:    "Oft ist ein zeitgesteuerter Job im Container die Ursache.",
		textRecurringMessages: "Einzelne Ausfälle meldet Qatlas Host alle 7 Tage gesammelt.",
	}
}

// recurringOf is what the status reports about containers of a stack that fail again and again; with any, width
// grows to their label.
func (m *Model) recurringOf(engine, stack string, width *int) []control.RecurringFailure {
	for i, st := range m.snap.status.Engine.Stacks {
		if st.Name == stack && inEngine(st.Engine, engine) && primary(m.snap.status.Engine.Stacks, i) && len(st.Recurring) > 0 {
			*width = max(*width, lipgloss.Width(kittui.Escape(m.text.Lookup(textDetailRecurring))))
			return st.Recurring
		}
	}
	return nil
}

// recurringLines are the rows about these containers: each with its usual time and latest failures, then what
// the pattern hints at and what it changes for the notifications.
func (m *Model) recurringLines(list []control.RecurringFailure, row func(label string, style kittui.TextStyle, value string) string) []string {
	if len(list) == 0 {
		return nil
	}
	t, label := m.text, kittui.Escape(m.text.Lookup(textDetailRecurring))
	var out []string
	for _, r := range list {
		var latest []string
		for _, at := range r.Failures[max(len(r.Failures)-shownRecurring, 0):] {
			latest = append(latest, at.In(m.loc).Format(lastRunLayout))
		}
		out = append(out, row(label, kittui.StyleWarn, t.Lookup(textRecurringLine, r.Container, r.Usual.In(m.loc).Format("15:04"))),
			row("", kittui.StyleText, t.Lookup(textRecurringLatest, len(r.Failures), strings.Join(latest, ", "))))
		label = ""
	}
	return append(out, row("", kittui.StyleHint, t.Lookup(textRecurringCause)), row("", kittui.StyleHint, t.Lookup(textRecurringMessages)))
}
