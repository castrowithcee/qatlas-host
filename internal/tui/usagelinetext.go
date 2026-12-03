package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the usage line and the footer rows.
const (
	textFieldUsage   kittui.TextID = "field.usage"
	textHintUsage    kittui.TextID = "hint.usage"
	textFieldFooter  kittui.TextID = "field.footer"
	textHintFooter   kittui.TextID = "hint.footer"
	textFooterOne    kittui.TextID = "footer.one"
	textFooterTwo    kittui.TextID = "footer.two"
	textUsageShown   kittui.TextID = "usage.shown"
	textUsageHidden  kittui.TextID = "usage.hidden"
	textCmdUsageName kittui.TextID = "cmd.usage.name"
)

func usageLineEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldUsage:   "Usage line",
		textHintUsage:    "CPU, RAM, swap, disk, GPU and network under the header, measured every two seconds",
		textFieldFooter:  "Footer",
		textHintFooter:   "with two lines, hints give way later when the room is short",
		textFooterOne:    "one line",
		textFooterTwo:    "two lines",
		textUsageShown:   "usage line shown",
		textUsageHidden:  "usage line hidden",
		textCmdUsageName: "usage",
	}
}

func usageLineGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldUsage:   "Auslastungszeile",
		textHintUsage:    "CPU, RAM, Swap, Platte, GPU und Netzwerk unter dem Kopf, alle zwei Sekunden gemessen",
		textFieldFooter:  "Fußzeile",
		textHintFooter:   "mit zwei Zeilen weichen Hinweise erst später, wenn der Platz knapp wird",
		textFooterOne:    "eine Zeile",
		textFooterTwo:    "zwei Zeilen",
		textUsageShown:   "Auslastungszeile eingeblendet",
		textUsageHidden:  "Auslastungszeile ausgeblendet",
		textCmdUsageName: "auslastung|usage",
	}
}
