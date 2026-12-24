package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the choice for a missing or empty folder.
const (
	textAskFolderEmpty    kittui.TextID = "ask.folderempty"
	textWhatFolderEmpty   kittui.TextID = "what.folderempty"
	textAnswerCreateEmpty kittui.TextID = "answer.createempty"
	textAnswerCloneRepo   kittui.TextID = "answer.clonerepo"
	textCaseEmpty         kittui.TextID = "case.empty"
	textChangeEmpty       kittui.TextID = "change.empty"
)

func emptyEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAskFolderEmpty:    "Create %s as an empty stack folder, or clone a repository into it?",
		textWhatFolderEmpty:   "Yes makes the changes listed below and sets no remote. Add one later on its row. The other answer asks for the SSH address and shows the host key first. Nothing changes before the last question.",
		textAnswerCreateEmpty: "create empty",
		textAnswerCloneRepo:   "clone a repository",
		textCaseEmpty:         "empty (the folder is missing or empty, and it becomes an empty stack folder without a remote or gets a clone)",
		textChangeEmpty:       "A git repository is started in the folder on branch main with one commit over an empty tree and no remote, and bound as a local stack folder. No file is written.",
	}
}

func emptyGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAskFolderEmpty:    "%s als leeren Stack-Ordner anlegen oder ein Repository hineinklonen?",
		textWhatFolderEmpty:   "Ja nimmt die unten aufgeführten Änderungen vor und setzt kein Remote. Füge eines später auf seiner Zeile hinzu. Die andere Antwort fragt zuerst nach der SSH-Adresse und zeigt den Hostschlüssel. Vor der letzten Frage ändert sich nichts.",
		textAnswerCreateEmpty: "leer anlegen",
		textAnswerCloneRepo:   "Repository klonen",
		textCaseEmpty:         "leer (der Ordner fehlt oder ist leer. Er wird ein leerer Stack-Ordner ohne Remote oder bekommt einen Klon)",
		textChangeEmpty:       "Im Ordner wird ein Git-Repository auf dem Branch main mit einem Commit über einen leeren Baum und ohne Remote angelegt und als lokaler Stack-Ordner gebunden. Es wird keine Datei geschrieben.",
	}
}
