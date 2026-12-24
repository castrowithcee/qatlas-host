package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The mark of a newer release in the header and the question about it before an installation.
const (
	textReleaseAvailable    kittui.TextID = "release.available"
	textTitleReleaseHint    kittui.TextID = "title.releasehint"
	textAskReleaseHint      kittui.TextID = "ask.releasehint"
	textWhatReleaseHint     kittui.TextID = "what.releasehint"
	textAnswerUpdateFirst   kittui.TextID = "answer.updatefirst"
	textAnswerInstallAnyway kittui.TextID = "answer.installanyway"
)

func releaseEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textReleaseAvailable:    "%s available",
		textTitleReleaseHint:    "Newer release",
		textAskReleaseHint:      "Qatlas Host %s is available. Update before you install?",
		textWhatReleaseHint:     "Fixes to recipes come with releases only. After an update, restart the interface and install then.",
		textAnswerUpdateFirst:   "Update first",
		textAnswerInstallAnyway: "Install anyway",
	}
}

func releaseGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textReleaseAvailable:    "%s verfügbar",
		textTitleReleaseHint:    "Neueres Release",
		textAskReleaseHint:      "Qatlas Host %s ist verfügbar. Vor dem Installieren aktualisieren?",
		textWhatReleaseHint:     "Korrekturen an Rezepten kommen nur mit einem Release. Nach dem Update die Oberfläche neu starten und dann installieren.",
		textAnswerUpdateFirst:   "Zuerst aktualisieren",
		textAnswerInstallAnyway: "Trotzdem installieren",
	}
}
