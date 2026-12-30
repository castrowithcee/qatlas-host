package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the question about files of a recipe changed by hand.
const (
	textTitleChangedByHand     kittui.TextID = "title.changedbyhand"
	textAskReplaceChanged      kittui.TextID = "software.changed.ask"
	textWhatReplaceChanged     kittui.TextID = "software.changed.what"
	textChangedUncommitted     kittui.TextID = "software.changed.uncommitted"
	textWhatChangedUncommitted kittui.TextID = "software.changed.uncommitted.what"
	textChangedOverwrite       kittui.TextID = "software.changed.overwrite"
	textChangedRemove          kittui.TextID = "software.changed.remove"
	textAnswerReplaceChanged   kittui.TextID = "answer.replacechanged"
)

var changedTexts = map[kittui.TextID][2]string{
	textTitleChangedByHand: {"Changed by hand", "Von Hand geändert"},
	textAskReplaceChanged:  {"Replace the files that were changed by hand?", "Die von Hand geänderten Dateien ersetzen?"},
	textWhatReplaceChanged: {"Nothing was changed yet. These files differ from what Qatlas Host wrote. Replacing gives up the lines marked with -, and an undo of the change brings them back.",
		"Noch wurde nichts geändert. Diese Dateien weichen von dem ab, was Qatlas Host geschrieben hat. Ersetzen verwirft die mit - markierten Zeilen. Ein Rückgängigmachen der Änderung holt sie zurück."},
	textChangedUncommitted: {"A file that would be removed has a change that is not committed.", "Eine Datei, die entfernt würde, hat eine nicht committete Änderung."},
	textWhatChangedUncommitted: {"Nothing was changed. In the area %[1]s, use %[2]s or %[3]s on the change, then try again.",
		"Nichts wurde geändert. Im Bereich %[1]s für die Änderung %[2]s oder %[3]s wählen, dann erneut versuchen."},
	textChangedOverwrite:     {"Changed by hand. It would be overwritten.", "Von Hand geändert. Sie würde überschrieben."},
	textChangedRemove:        {"Changed by hand. It would be removed.", "Von Hand geändert. Sie würde entfernt."},
	textAnswerReplaceChanged: {"Replace", "Ersetzen"},
}

func changedEnglish() map[kittui.TextID]string { return pickTexts(changedTexts, 0) }
func changedGerman() map[kittui.TextID]string  { return pickTexts(changedTexts, 1) }
