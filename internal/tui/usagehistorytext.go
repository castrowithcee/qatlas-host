package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the usage history settings in Settings > General.
const (
	textFieldHistory        kittui.TextID = "field.history"
	textHintHistory         kittui.TextID = "hint.history"
	textHintHistoryBroken   kittui.TextID = "hint.history.broken"
	textHistOn              kittui.TextID = "history.on"
	textHistOff             kittui.TextID = "history.off"
	textFieldHistoryRaw     kittui.TextID = "field.history.raw"
	textHintHistoryRaw      kittui.TextID = "hint.history.raw"
	textFieldHistoryMinutes kittui.TextID = "field.history.minutes"
	textHintHistoryMinutes  kittui.TextID = "hint.history.minutes"
	textFieldHistoryHours   kittui.TextID = "field.history.hours"
	textHintHistoryHours    kittui.TextID = "hint.history.hours"
	textHistBadDuration     kittui.TextID = "history.badduration"

	textTitleHistory kittui.TextID = "title.history"
	textAskHistory   kittui.TextID = "ask.history"
	textWhatHistory  kittui.TextID = "what.history"
	textHistSaved    kittui.TextID = "history.saved"
)

func historyEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldHistory:        "Usage history",
		textHintHistory:         "records the load of the host. With off, recording stops and existing data ages out",
		textHintHistoryBroken:   "the settings file cannot be used, so there is no history and no change here",
		textHistOn:              "on",
		textHistOff:             "off",
		textFieldHistoryRaw:     "Keep raw values",
		textHintHistoryRaw:      "10-second values, 1h to 7d, such as 24h or 1d",
		textFieldHistoryMinutes: "Keep minutes",
		textHintHistoryMinutes:  "values per minute, 1d to 90d, at least as long as raw values",
		textFieldHistoryHours:   "Keep hours",
		textHintHistoryHours:    "values per hour, 7d to 1825d, at least as long as minutes",
		textHistBadDuration:     "%s is not a duration: %s",

		textTitleHistory: "Usage history",
		textAskHistory:   "Change the settings of the usage history?",
		textWhatHistory: "The host service follows at once. Turned off, it stops measuring and writing, and existing data is deleted as it " +
			"ages past its retention. A shorter retention deletes the surplus within the hour. Runs with sudo.",
		textHistSaved: "The settings of the usage history are saved.",
	}
}

func historyGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldHistory:        "Verlauf der Auslastung",
		textHintHistory:         "zeichnet die Last des Hosts auf. Mit aus endet das Aufzeichnen, vorhandene Daten altern aus",
		textHintHistoryBroken:   "die Einstellungsdatei ist nicht nutzbar, daher gibt es keinen Verlauf und hier keine Änderung",
		textHistOn:              "an",
		textHistOff:             "aus",
		textFieldHistoryRaw:     "Rohwerte behalten",
		textHintHistoryRaw:      "Werte alle 10 Sekunden, 1h bis 7d, etwa 24h oder 1d",
		textFieldHistoryMinutes: "Minuten behalten",
		textHintHistoryMinutes:  "Werte je Minute, 1d bis 90d, mindestens so lange wie Rohwerte",
		textFieldHistoryHours:   "Stunden behalten",
		textHintHistoryHours:    "Werte je Stunde, 7d bis 1825d, mindestens so lange wie Minuten",
		textHistBadDuration:     "%s ist keine Dauer: %s",

		textTitleHistory: "Verlauf der Auslastung",
		textAskHistory:   "Die Einstellungen des Verlaufs ändern?",
		textWhatHistory: "Der Host-Dienst folgt sofort. Ausgeschaltet misst und schreibt er nicht mehr, und vorhandene Daten werden gelöscht, " +
			"sobald sie die Aufbewahrung überschreiten. Eine kürzere Aufbewahrung löscht das Überzählige innerhalb der Stunde. Das läuft mit sudo.",
		textHistSaved: "Die Einstellungen des Verlaufs sind gespeichert.",
	}
}
