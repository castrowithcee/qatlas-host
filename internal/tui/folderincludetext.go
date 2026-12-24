package tui

import (
	"maps"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of choosing unclear files into the first commit of a folder of files; the catalog takes those of its stacks
// staying stopped along.
const (
	textAnswerChoose  kittui.TextID = "answer.choose"
	textTitleInclude  kittui.TextID = "title.include"
	textFieldInclude  kittui.TextID = "field.include"
	textHintInclude   kittui.TextID = "hint.include"
	textHeadUnclear   kittui.TextID = "head.unclear"
	textUnclearHint   kittui.TextID = "unclear.hint"
	textUnclearChosen kittui.TextID = "unclear.chosen"
	textUnclearLeft   kittui.TextID = "unclear.left"
	textUnclearForm   kittui.TextID = "unclear.form"
	// textExcludedChoosable marks a left-out file of a move preview that source move --include can take.
	textExcludedChoosable kittui.TextID = "excluded.choosable"
)

func includeEnglish() map[kittui.TextID]string {
	out := map[kittui.TextID]string{
		textAnswerChoose:      "choose files",
		textTitleInclude:      "Choose unclear files",
		textFieldInclude:      "Files to take",
		textHintInclude:       "space ticks a file. Ticked files go into the first commit, the others stay out",
		textHeadUnclear:       "Unclear files (%d), data or a secret may be in them",
		textUnclearHint:       "They stay out unless you choose them. Choosing replans the folder. A chosen file with secret content is still checked before anything is pushed.",
		textUnclearChosen:     "[x] %s: %s",
		textUnclearLeft:       "[ ] %s: %s",
		textUnclearForm:       "%s (%s)",
		textExcludedChoosable: "%s: %s, can be chosen with qhost source move --include",
	}
	maps.Copy(out, folderStartEnglish())
	return out
}

func includeGerman() map[kittui.TextID]string {
	out := map[kittui.TextID]string{
		textAnswerChoose:      "Dateien wählen",
		textTitleInclude:      "Unklare Dateien wählen",
		textFieldInclude:      "Dateien übernehmen",
		textHintInclude:       "Leertaste wählt eine Datei. Gewählte Dateien kommen in den ersten Commit, die anderen bleiben draußen",
		textHeadUnclear:       "Unklare Dateien (%d), Daten oder ein Secret können darin liegen",
		textUnclearHint:       "Sie bleiben draußen, solange du sie nicht wählst. Die Wahl plant den Ordner neu. Eine gewählte Datei mit Secret-Inhalt wird vor jedem Push weiter geprüft.",
		textUnclearChosen:     "[x] %s: %s",
		textUnclearLeft:       "[ ] %s: %s",
		textUnclearForm:       "%s (%s)",
		textExcludedChoosable: "%s: %s, mit qhost source move --include wählbar",
	}
	maps.Copy(out, folderStartGerman())
	return out
}
