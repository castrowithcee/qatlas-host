package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the display name of the host in Settings > General.
const (
	textFieldDisplayName  kittui.TextID = "field.displayname"
	textHintDisplayName   kittui.TextID = "hint.displayname"
	textHintDisplayBroken kittui.TextID = "hint.displayname.broken"
	textDisplayBad        kittui.TextID = "displayname.bad"

	textTitleDisplayName kittui.TextID = "title.displayname"
	textAskDisplayName   kittui.TextID = "ask.displayname"
	textWhatDisplayName  kittui.TextID = "what.displayname"
	textDisplaySaved     kittui.TextID = "displayname.saved"

	textOvDisplayName kittui.TextID = "overview.displayname"
)

func displayNameEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldDisplayName:  "Display name",
		textHintDisplayName:   "a short name for people, such as Shop production, shown next to the host name in messages. Changing it needs sudo",
		textHintDisplayBroken: "the file cannot be used, so there is no name and no change here",
		textDisplayBad:        "The display name is at most %d characters of text without control characters.",
		textOvDisplayName:     "Display name",

		textTitleDisplayName: "Display name",
		textAskDisplayName:   "Change the display name of this host?",
		textWhatDisplayName: "Messages of the host and of every deploy service, the Overview and the control stations that ask this host show the name " +
			"next to the host name, which stays as it is. The services follow at once. Runs with sudo.",
		textDisplaySaved: "The display name is saved.",
	}
}

func displayNameGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldDisplayName:  "Anzeigename",
		textHintDisplayName:   "ein kurzer Name für Menschen, etwa Shop production, der in Nachrichten neben dem Hostnamen steht. Ändern braucht sudo",
		textHintDisplayBroken: "die Datei ist nicht nutzbar, daher gibt es keinen Namen und hier keine Änderung",
		textDisplayBad:        "Der Anzeigename hat höchstens %d Zeichen Text ohne Steuerzeichen.",
		textOvDisplayName:     "Anzeigename",

		textTitleDisplayName: "Anzeigename",
		textAskDisplayName:   "Den Anzeigenamen dieses Hosts ändern?",
		textWhatDisplayName: "Nachrichten des Hosts und jedes Deploy-Dienstes, die Übersicht und die Leitstellen, die diesen Host abfragen, zeigen den Namen " +
			"neben dem Hostnamen, der bleibt, wie er ist. Die Dienste folgen sofort. Das läuft mit sudo.",
		textDisplaySaved: "Der Anzeigename ist gespeichert.",
	}
}
