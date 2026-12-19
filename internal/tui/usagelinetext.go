package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the usage line.
const (
	textUsageShown   kittui.TextID = "usage.shown"
	textUsageHidden  kittui.TextID = "usage.hidden"
	textCmdUsageName kittui.TextID = "cmd.usage.name"
)

func usageLineEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textUsageShown:   "usage line shown",
		textUsageHidden:  "usage line hidden",
		textCmdUsageName: "usage",
	}
}

func usageLineGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textUsageShown:   "Auslastungszeile eingeblendet",
		textUsageHidden:  "Auslastungszeile ausgeblendet",
		textCmdUsageName: "auslastung|usage",
	}
}
