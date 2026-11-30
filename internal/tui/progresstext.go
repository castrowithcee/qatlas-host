package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the progress view of an update and of the message at its end.
const (
	textTitleUpdateDone     kittui.TextID = "title.updatedone"
	textProgressTitle       kittui.TextID = "progress.title"
	textProgressRunning     kittui.TextID = "progress.running"
	textProgressDone        kittui.TextID = "progress.done"
	textProgressWaiting     kittui.TextID = "progress.waiting"
	textProgressStarting    kittui.TextID = "progress.starting"
	textProgressStepNow     kittui.TextID = "progress.stepnow"
	textProgressLog         kittui.TextID = "progress.log"
	textProgressNotice      kittui.TextID = "progress.notice"
	textProgressNoticeStack kittui.TextID = "progress.noticestack"
	textProgressNoticeLog   kittui.TextID = "progress.noticelog"
)

func progressEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleUpdateDone:     "Update finished",
		textProgressTitle:       "Update of %s",
		textProgressRunning:     "running %d/%d",
		textProgressDone:        "finished: %d ok, %d failed",
		textProgressWaiting:     "waiting",
		textProgressStarting:    "waiting for the run to start…",
		textProgressStepNow:     "running %s",
		textProgressLog:         "Log of run %s",
		textProgressNotice:      "Update of %s finished: %d ok, %d failed",
		textProgressNoticeStack: "%s: %s",
		textProgressNoticeLog:   "Show log opens the run log in Runs.",
	}
}

func progressGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleUpdateDone:     "Update beendet",
		textProgressTitle:       "Update von %s",
		textProgressRunning:     "läuft %d/%d",
		textProgressDone:        "beendet: %d ok, %d fehlgeschlagen",
		textProgressWaiting:     "wartet",
		textProgressStarting:    "wartet auf den Start des Laufs…",
		textProgressStepNow:     "läuft %s",
		textProgressLog:         "Log des Laufs %s",
		textProgressNotice:      "Update von %s beendet: %d ok, %d fehlgeschlagen",
		textProgressNoticeStack: "%s: %s",
		textProgressNoticeLog:   "Log zeigen öffnet das Lauflog in Läufe.",
	}
}
