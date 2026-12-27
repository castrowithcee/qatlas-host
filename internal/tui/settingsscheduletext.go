package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the schedule page.
const (
	textScheduleTitle    kittui.TextID = "schedule.title"
	textScheduleAnchor   kittui.TextID = "schedule.anchor"
	textScheduleLine     kittui.TextID = "schedule.line"
	textScheduleNotSet   kittui.TextID = "schedule.notset"
	textScheduleProblem  kittui.TextID = "schedule.problem"
	textPlaceBackup      kittui.TextID = "schedule.place.backup"
	textPlaceDeployment  kittui.TextID = "schedule.place.deployment"
	textPlaceHostUpdates kittui.TextID = "schedule.place.hostupdates"
	textFieldAnchor      kittui.TextID = "field.anchor"
	textHintAnchor       kittui.TextID = "hint.anchor"
	textFieldGap         kittui.TextID = "field.gap"
	textHintGap          kittui.TextID = "hint.gap"
	textAskSchedule      kittui.TextID = "ask.schedule"
	textWhatSchedule     kittui.TextID = "what.schedule"
	textPageSchedule     kittui.TextID = "page.schedule"
	textTitleSchedule    kittui.TextID = "title.schedule"
	textHintScheduleDays kittui.TextID = "hint.scheduledays"
	textHintScheduleLen  kittui.TextID = "hint.schedulelen"
	textWindowHostHint   kittui.TextID = "window.hosthint"
)

func scheduleEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textScheduleTitle:    "Schedule of the host",
		textScheduleAnchor:   "%s: anchor %s, gap %s, time zone %s",
		textScheduleLine:     "%s: %s, %s",
		textScheduleNotSet:   "not set up yet",
		textScheduleProblem:  "The schedule cannot be read: %s.",
		textPlaceBackup:      "Backup",
		textPlaceDeployment:  "Deployment",
		textPlaceHostUpdates: "Updates of the host",
		textFieldAnchor:      "Anchor",
		textHintAnchor:       "HH:MM, the start of the backup. Deployment and updates follow",
		textFieldGap:         "Gap",
		textHintGap:          "between two places, 15m to 8h, such as 2h",
		textAskSchedule:      "Change the schedule of the host?",
		textWhatSchedule:     "The maintenance window follows the deployment place within seconds.",
		textPageSchedule:     "Schedule",
		textTitleSchedule:    "Change the schedule",
		textHintScheduleDays: "daily, or weekdays such as mon,thu. Applies to every place",
		textHintScheduleLen:  "how long the deployment place stays open, 1m to 12h, such as 2h",
		textWindowHostHint:   "The host window follows the Deployment place of the schedule. Change it on the Schedule page.",
	}
}

func scheduleGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textScheduleTitle:    "Zeitplan des Hosts",
		textScheduleAnchor:   "%s: Anker %s, Abstand %s, Zeitzone %s",
		textScheduleLine:     "%s: %s, %s",
		textScheduleNotSet:   "noch nicht eingerichtet",
		textScheduleProblem:  "Der Zeitplan kann nicht gelesen werden: %s.",
		textPlaceBackup:      "Backup",
		textPlaceDeployment:  "Deployment",
		textPlaceHostUpdates: "Updates des Hosts",
		textFieldAnchor:      "Anker",
		textHintAnchor:       "HH:MM, Beginn des Backups. Deployment und Updates folgen",
		textFieldGap:         "Abstand",
		textHintGap:          "zwischen zwei Plätzen, 15m bis 8h, etwa 2h",
		textAskSchedule:      "Den Zeitplan des Hosts ändern?",
		textWhatSchedule:     "Das Wartungsfenster folgt dem Platz des Deployments innerhalb von Sekunden.",
		textPageSchedule:     "Zeitplan",
		textTitleSchedule:    "Zeitplan ändern",
		textHintScheduleDays: "daily oder Wochentage wie mon,thu. Gilt für jeden Platz",
		textHintScheduleLen:  "wie lange der Platz Deployment offen bleibt, 1m bis 12h, etwa 2h",
		textWindowHostHint:   "Das Fenster des Hosts folgt dem Platz Deployment des Zeitplans. Ändere es auf der Seite Zeitplan.",
	}
}
