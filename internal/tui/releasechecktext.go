package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// textReleaseAvailable is the mark of a newer release in the header.
const textReleaseAvailable kittui.TextID = "release.available"

func releaseEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textReleaseAvailable: "%s available",
	}
}

func releaseGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textReleaseAvailable: "%s verfügbar",
	}
}
