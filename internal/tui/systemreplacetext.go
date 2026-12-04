package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of replacing a file that the editor does not open. Paths and sizes come in as arguments.
const (
	textTitleReplace     kittui.TextID = "title.replace"
	textWhatReplacePick  kittui.TextID = "what.replacepick"
	textAnswerPickSource kittui.TextID = "answer.picksource"
	textReplacePicking   kittui.TextID = "replace.picking"
	textReplaceNotFile   kittui.TextID = "replace.notfile"
	textKeyReplaceSource kittui.TextID = "key.replacesource"
	textAskFileReplace   kittui.TextID = "ask.filereplace"
	textReplaceFinal     kittui.TextID = "replace.final"
)

func fileReplaceEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleReplace:     "Replace with file",
		textWhatReplacePick:  "Nothing is changed yet. You choose the file in the browser next, then confirm the replacement.",
		textAnswerPickSource: "choose file",
		textReplacePicking:   "Choose the file that replaces %s: enter takes the marked file, esc goes up, and esc at the top cancels.",
		textReplaceNotFile:   "%s is no regular file. Choose a regular file.",
		textKeyReplaceSource: "use as source",
		textAskFileReplace:   "Replace the content of %s with the content of %s. The owner, group and mode of the target stay.",
		textReplaceFinal:     "This is final: the target is larger than %d MiB, so the journal keeps nothing of it and it cannot be undone.",
	}
}

func fileReplaceGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleReplace:     "Durch Datei ersetzen",
		textWhatReplacePick:  "Noch ändert sich nichts. Du wählst als Nächstes die Datei im Browser und bestätigst dann das Ersetzen.",
		textAnswerPickSource: "Datei wählen",
		textReplacePicking:   "Wähle die Datei, die %s ersetzt: Enter nimmt die markierte Datei, Esc geht nach oben, Esc ganz oben bricht ab.",
		textReplaceNotFile:   "%s ist keine normale Datei. Wähle eine normale Datei.",
		textKeyReplaceSource: "als Quelle nehmen",
		textAskFileReplace:   "Den Inhalt von %s durch den Inhalt von %s ersetzen. Besitzer, Gruppe und Modus des Ziels bleiben.",
		textReplaceFinal:     "Das ist endgültig: Das Ziel ist größer als %d MiB, das Journal behält nichts davon, es lässt sich nicht rückgängig machen.",
	}
}
