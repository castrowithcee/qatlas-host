package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

const (
	textTitleWork      kittui.TextID = "title.work"
	textKeyWork        kittui.TextID = "key.work"
	textAnswerProgress kittui.TextID = "answer.progress"
	textWorkAction     kittui.TextID = "work.action"
	textWorkRun        kittui.TextID = "work.run"
	textWorkWindow     kittui.TextID = "work.window"
	textWorkCount      kittui.TextID = "work.count"
	textWorkNone       kittui.TextID = "work.none"
	textWorkEnd        kittui.TextID = "work.end"
	textWorkOK         kittui.TextID = "work.ok"
	textWorkNotReady   kittui.TextID = "work.notready"
	textWorkFailed     kittui.TextID = "work.failed"
	textWorkEnded      kittui.TextID = "work.ended"
)

func hostWorkEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleWork:      "Running work",
		textKeyWork:        "running work",
		textAnswerProgress: "show progress",
		textWorkAction:     "%s %s",
		textWorkRun:        "Run %s",
		textWorkWindow:     "Maintenance window",
		textWorkCount:      "%d running",
		textWorkNone:       "Nothing is running.",
		textWorkEnd:        "%s: %s",
		textWorkOK:         "succeeded",
		textWorkNotReady:   "not ready",
		textWorkFailed:     "failed",
		textWorkEnded:      "ended",
	}
}

func hostWorkGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleWork:      "Laufende Arbeit",
		textKeyWork:        "laufende Arbeit",
		textAnswerProgress: "Fortschritt zeigen",
		textWorkAction:     "%s %s",
		textWorkRun:        "Lauf %s",
		textWorkWindow:     "Wartungsfenster",
		textWorkCount:      "%d laufend",
		textWorkNone:       "Es läuft nichts.",
		textWorkEnd:        "%s: %s",
		textWorkOK:         "erfolgreich",
		textWorkNotReady:   "nicht bereit",
		textWorkFailed:     "gescheitert",
		textWorkEnded:      "beendet",
	}
}
