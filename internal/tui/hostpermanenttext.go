package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the second question after a refusal that the option permanent lifts.
const (
	textPermanentQuestion kittui.TextID = "permanent.question"
	textPermanentWarning  kittui.TextID = "permanent.warning"
)

func permanentEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPermanentQuestion: "Refused: %s Do it anyway?",
		textPermanentWarning: "This skips the check that refused it. The change cannot be undone, and the journal keeps no state to restore. " +
			"Runs with sudo.",
	}
}

func permanentGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPermanentQuestion: "Verweigert: %s Trotzdem ausführen?",
		textPermanentWarning: "Das überspringt die Prüfung, die es verweigert hat. Die Änderung kann nicht rückgängig gemacht werden, " +
			"und das Journal hält keinen Zustand zum Wiederherstellen. Läuft mit sudo.",
	}
}
