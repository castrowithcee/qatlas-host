package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the second question of a commit that was refused because a stack of the files does not load. Root
// may override that refusal once; the question says what the override does and what stays refused.
const (
	textTitleCommitForce kittui.TextID = "title.commitforce"
	textAskCommitForce   kittui.TextID = "ask.commitforce"
	textWhatCommitForce  kittui.TextID = "what.commitforce"
)

func stackChangesForceEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleCommitForce: "Commit anyway",
		textAskCommitForce:   "A stack of %s does not load. Commit the files anyway?",
		textWhatCommitForce: "Warning: this overrides the check that every stack of the files loads, and the action log records it. " +
			"The stack is not deployed until it loads again. New files other than compose, .env and settings files stay refused. %s",
	}
}

func stackChangesForceGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleCommitForce: "Trotzdem committen",
		textAskCommitForce:   "Ein Stack von %s lädt nicht. Die Dateien trotzdem committen?",
		textWhatCommitForce: "Warnung: Das hebt die Prüfung auf, dass jeder Stack der Dateien lädt, und das Aktionsprotokoll hält es fest. " +
			"Der Stack wird erst wieder ausgerollt, wenn er lädt. Neue Dateien außer Compose-, .env- und Einstellungsdateien bleiben gesperrt. %s",
	}
}
