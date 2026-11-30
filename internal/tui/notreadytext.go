package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of a run that started the stack but ended not-ready, and of the notification events about it.
const (
	textResultNotReady   kittui.TextID = "result.notready"
	textStateNotReady    kittui.TextID = "state.notready"
	textStateNotReadyS   kittui.TextID = "state.notready.short"
	textOutcomeNotReady  kittui.TextID = "outcome.notready"
	textPromoteNotReady  kittui.TextID = "promote.notready"
	textRollbackNotReady kittui.TextID = "rollback.notready"
	textEventNotReady    kittui.TextID = "event.notready"
	textEventReady       kittui.TextID = "event.ready"
)

func notReadyEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textResultNotReady:   "started, not ready",
		textStateNotReady:    "not ready",
		textStateNotReadyS:   "unready",
		textOutcomeNotReady:  "not ready",
		textPromoteNotReady:  "The promotion to %s started the stack, but it is not ready. Run %s has the log.",
		textRollbackNotReady: "The return of %s started the stack and pinned it, but it is not ready. Run %s has the log.",
		textEventNotReady:    "not-ready",
		textEventReady:       "ready",
	}
}

func notReadyGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textResultNotReady:   "gestartet, nicht bereit",
		textStateNotReady:    "nicht bereit",
		textStateNotReadyS:   "n. bereit",
		textOutcomeNotReady:  "nicht bereit",
		textPromoteNotReady:  "Die Übernahme für %s hat den Stack gestartet, er ist aber nicht bereit. Der Lauf %s hat das Log.",
		textRollbackNotReady: "Das Zurücksetzen von %s hat den Stack gestartet und festgehalten, er ist aber nicht bereit. Der Lauf %s hat das Log.",
		textEventNotReady:    "not-ready",
		textEventReady:       "ready",
	}
}
