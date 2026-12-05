package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the release mark and its switch.
const (
	textReleaseAvailable kittui.TextID = "release.available"
	textFieldRelease     kittui.TextID = "field.release"
	textHintRelease      kittui.TextID = "hint.release"
)

func releaseEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textReleaseAvailable: "%s available",
		textFieldRelease:     "Check for new versions",
		textHintRelease:      "Asks GitHub for a newer stable release at start and at most once a day, and shows it in the header; QHOST_NO_UPDATE_CHECK=1 turns it off",
	}
}

func releaseGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textReleaseAvailable: "%s verfügbar",
		textFieldRelease:     "Auf neue Versionen prüfen",
		textHintRelease:      "Fragt GitHub beim Start und höchstens einmal am Tag nach einem neueren stabilen Release und zeigt es im Kopf an; QHOST_NO_UPDATE_CHECK=1 schaltet es ab",
	}
}
