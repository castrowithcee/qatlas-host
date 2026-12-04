package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of ending the run of a stack.
const (
	textKeyCancelRun   kittui.TextID = "key.cancelrun"
	textTitleCancelRun kittui.TextID = "title.cancelrun"
	textAskCancelRun   kittui.TextID = "ask.cancelrun"
	textWhatCancelRun  kittui.TextID = "what.cancelrun"
	textDoneCancelRun  kittui.TextID = "done.cancelrun"
)

func cancelRunEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCancelRun:   "cancel run",
		textTitleCancelRun: "Cancel run",
		textAskCancelRun:   "Cancel the run of stack %s?",
		textWhatCancelRun:  "The run ends as cancelled. The stack is rolled back if the run already changed it, and its data is restored from the backup of the run.",
		textDoneCancelRun:  "The run of stack %s is told to end. Its result follows in Runs, with the reason cancelled.",
	}
}

func cancelRunGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCancelRun:   "Lauf abbrechen",
		textTitleCancelRun: "Lauf abbrechen",
		textAskCancelRun:   "Den Lauf des Stacks %s abbrechen?",
		textWhatCancelRun:  "Der Lauf endet als abgebrochen. Der Stack wird zurückgerollt, falls der Lauf ihn schon verändert hat, und seine Daten werden aus dem Backup des Laufs wiederhergestellt.",
		textDoneCancelRun:  "Der Lauf des Stacks %s wird beendet. Sein Ergebnis steht danach unter Läufe, mit dem Grund cancelled.",
	}
}
