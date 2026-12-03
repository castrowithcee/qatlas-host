package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the pages of the stack detail.
const (
	textTabOverview     kittui.TextID = "detail.tab.overview"
	textTabRules        kittui.TextID = "detail.tab.rules"
	textTabBackup       kittui.TextID = "detail.tab.backup"
	textTabCompose      kittui.TextID = "detail.tab.compose"
	textTabCheck        kittui.TextID = "detail.tab.check"
	textDetailTabFailed kittui.TextID = "detail.tab.failed"
)

func detailTabEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTabOverview:     "Overview",
		textTabRules:        "Update rules",
		textTabBackup:       "Backup",
		textTabCompose:      "Compose",
		textTabCheck:        "Check",
		textDetailTabFailed: "The settings of the stack could not be read. Reload reads them again.",
	}
}

func detailTabGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTabOverview:     "Übersicht",
		textTabRules:        "Update-Regeln",
		textTabBackup:       "Backup",
		textTabCompose:      "Compose",
		textTabCheck:        "Prüfung",
		textDetailTabFailed: "Die Einstellungen des Stacks ließen sich nicht lesen. Neu laden liest sie erneut.",
	}
}
