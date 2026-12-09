package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The report setting of a channel of the host: how often it gets the security report.
const (
	textFieldReport  kittui.TextID = "field.report"
	textHintReport   kittui.TextID = "hint.report"
	textReportOff    kittui.TextID = "report.off"
	textReportDaily  kittui.TextID = "report.daily"
	textReportWeekly kittui.TextID = "report.weekly"
)

func notifyReportEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldReport: "Security report",
		textHintReport: "how often this channel gets the security report with the score, findings, banned addresses and pending updates. " +
			"It is sent at the start of the host updates in the schedule: daily every day, weekly on Monday",
		textReportOff:    "off",
		textReportDaily:  "daily",
		textReportWeekly: "weekly",
	}
}

func notifyReportGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldReport: "Sicherheitsbericht",
		textHintReport: "wie oft dieser Kanal den Sicherheitsbericht mit Punktzahl, Befunden, gesperrten Adressen und ausstehenden Updates erhält. " +
			"Er geht zu Beginn der Host-Updates im Zeitplan: täglich jeden Tag, wöchentlich montags",
		textReportOff:    "aus",
		textReportDaily:  "täglich",
		textReportWeekly: "wöchentlich",
	}
}

// storedReport is the setting a channel of the host has: one stored without it gets weekly.
func storedReport(r string) string {
	if r == "" {
		return control.NotifyReportWeekly
	}
	return r
}

// reportLabel is the text of a setting, empty for a channel that has none (a channel of a deploy service).
func (m *Model) reportLabel(r string) string {
	switch r {
	case control.NotifyReportOff:
		return m.text.Lookup(textReportOff)
	case control.NotifyReportDaily:
		return m.text.Lookup(textReportDaily)
	case control.NotifyReportWeekly:
		return m.text.Lookup(textReportWeekly)
	}
	return ""
}

// reportFields is the report setting of a form; only the channels of the host have it.
func (m *Model) reportFields(current string) []kittui.FormField {
	if m.set.page != pageHostNotify {
		return nil
	}
	return []kittui.FormField{{ID: "report", Kind: kittui.FieldChoice, Label: textFieldReport, Hint: textHintReport,
		Choices: []kittui.Choice{choice(control.NotifyReportOff, textReportOff), choice(control.NotifyReportDaily, textReportDaily),
			choice(control.NotifyReportWeekly, textReportWeekly)},
		Value: kittui.FormValue{Choice: kittui.ChoiceID(storedReport(current))}}}
}
