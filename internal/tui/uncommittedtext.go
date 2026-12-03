package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts that lead from a stack to the uncommitted changes of its folder.
const (
	textAnswerChanges    kittui.TextID = "answer.changes"
	textTitleLocalChange kittui.TextID = "title.localchanges"
	textSavedUncommitted kittui.TextID = "stackfiles.saveduncommitted"
	textRefusedLocal     kittui.TextID = "stackchanges.refusedlocal"
)

func uncommittedEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAnswerChanges:    "show changes",
		textTitleLocalChange: "Uncommitted changes",
		textSavedUncommitted: "Saved, not committed yet. %s commits the folder.",
		textRefusedLocal:     "Refused: the stack folder has uncommitted changes.",
	}
}

func uncommittedGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAnswerChanges:    "Änderungen zeigen",
		textTitleLocalChange: "Nicht committete Änderungen",
		textSavedUncommitted: "Gespeichert, noch nicht committet. %s committet den Ordner.",
		textRefusedLocal:     "Abgelehnt: Der Stack-Ordner hat nicht committete Änderungen.",
	}
}
