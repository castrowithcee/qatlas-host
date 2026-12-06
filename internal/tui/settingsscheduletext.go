package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the schedule on the window page.
const (
	textScheduleTitle      kittui.TextID = "schedule.title"
	textScheduleAnchor     kittui.TextID = "schedule.anchor"
	textScheduleLine       kittui.TextID = "schedule.line"
	textScheduleNotSet     kittui.TextID = "schedule.notset"
	textScheduleProblem    kittui.TextID = "schedule.problem"
	textPlaceBackup        kittui.TextID = "schedule.place.backup"
	textPlaceDeployment    kittui.TextID = "schedule.place.deployment"
	textPlaceHostUpdates   kittui.TextID = "schedule.place.hostupdates"
	textFieldAnchor        kittui.TextID = "field.anchor"
	textHintAnchor         kittui.TextID = "hint.anchor"
	textFieldGap           kittui.TextID = "field.gap"
	textHintGap            kittui.TextID = "hint.gap"
	textProblemAnchorStart kittui.TextID = "problem.anchorstart"
	textAskSchedule        kittui.TextID = "ask.schedule"
	textWhatSchedule       kittui.TextID = "what.schedule"
)

func scheduleEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textScheduleTitle:      "Schedule of the host",
		textScheduleAnchor:     "%s: anchor %s, gap %s",
		textScheduleLine:       "%s: %s, %s",
		textScheduleNotSet:     "not set up yet",
		textScheduleProblem:    "The schedule cannot be read: %s. The maintenance window below still applies.",
		textPlaceBackup:        "Backup",
		textPlaceDeployment:    "Deployment",
		textPlaceHostUpdates:   "Updates of the host",
		textFieldAnchor:        "Anchor",
		textHintAnchor:         "HH:MM, the start of the backup; deployment and updates follow",
		textFieldGap:           "Gap",
		textHintGap:            "between two places, 15m to 8h, such as 2h",
		textProblemAnchorStart: "The start of the deployment moves the anchor. Change the anchor and the gap, or the start, not both.",
		textAskSchedule:        "Change the schedule of the host?",
		textWhatSchedule:       "The maintenance window follows the deployment place within seconds.",
	}
}

func scheduleGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textScheduleTitle:      "Zeitplan des Hosts",
		textScheduleAnchor:     "%s: Anker %s, Abstand %s",
		textScheduleLine:       "%s: %s, %s",
		textScheduleNotSet:     "noch nicht eingerichtet",
		textScheduleProblem:    "Der Zeitplan kann nicht gelesen werden: %s. Das Wartungsfenster darunter gilt weiter.",
		textPlaceBackup:        "Backup",
		textPlaceDeployment:    "Deployment",
		textPlaceHostUpdates:   "Updates des Hosts",
		textFieldAnchor:        "Anker",
		textHintAnchor:         "HH:MM, Beginn des Backups; Deployment und Updates folgen",
		textFieldGap:           "Abstand",
		textHintGap:            "zwischen zwei Plätzen, 15m bis 8h, etwa 2h",
		textProblemAnchorStart: "Der Beginn des Deployments verschiebt den Anker. Ändere Anker und Abstand oder den Beginn, nicht beides.",
		textAskSchedule:        "Den Zeitplan des Hosts ändern?",
		textWhatSchedule:       "Das Wartungsfenster folgt dem Platz des Deployments innerhalb von Sekunden.",
	}
}
