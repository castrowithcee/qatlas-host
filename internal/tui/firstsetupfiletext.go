package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the setup from a file.
const (
	textKeyFsFile           kittui.TextID = "key.fsfile"
	textTitleFsFile         kittui.TextID = "title.fsfile"
	textTitleFsFilePassword kittui.TextID = "title.fsfilepassword"
	textLeadFsFile          kittui.TextID = "lead.fsfile"
	textLeadFsFilePassword  kittui.TextID = "lead.fsfilepassword"
	textFieldFsFile         kittui.TextID = "field.fsfile"
	textHintFsFile          kittui.TextID = "hint.fsfile"
	textFsFileOr            kittui.TextID = "fs.file.or"
	textFsFileBad           kittui.TextID = "fs.file.bad"
	textFsFileUnused        kittui.TextID = "fs.file.unused"
	textFsFileWaits         kittui.TextID = "fs.file.waits"
	textFsFileAgain         kittui.TextID = "fs.file.again"
	textFsFileNothing       kittui.TextID = "fs.file.nothing"
	textAskFsFile           kittui.TextID = "ask.fs.file"
	textFsFileWhat          kittui.TextID = "fs.file.what"
	textFsFileEntries       kittui.TextID = "fs.file.entries"
	textFsFileEntry         kittui.TextID = "fs.file.entry"
	textFsFileEntryName     kittui.TextID = "fs.file.entryname"
	textFsFileWay           kittui.TextID = "fs.file.way"
	textFsFileHasPassword   kittui.TextID = "fs.file.haspassword"
	textFsFileChanges       kittui.TextID = "fs.file.changes"
	textFsFileStep          kittui.TextID = "fs.file.step"
	textFsFileAreas         kittui.TextID = "fs.file.areas"
	textFsFileLater         kittui.TextID = "fs.file.later"
	textFsFileStillOpen     kittui.TextID = "fs.file.stillopen"
	textFsEntryRuns         kittui.TextID = "fs.entry.runs"
	textFsEntryDone         kittui.TextID = "fs.entry.done"
	textFsEntryNoFit        kittui.TextID = "fs.entry.nofit"
	textFsEntryElsewhere    kittui.TextID = "fs.entry.elsewhere"
	textFsEntrySkipped      kittui.TextID = "fs.entry.skipped"
	textFsWaySetup          kittui.TextID = "fs.way.setup"
	textFsWayRecipes        kittui.TextID = "fs.way.recipes"
)

func firstSetupFileEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFsFile:           "setup file",
		textTitleFsFile:         "Setup from a file",
		textTitleFsFilePassword: "Password of the new administrator",
		textLeadFsFile: "Paste your setup file, as qhost profile template prints it. Qatlas Host checks it, shows per entry what fits and every " +
			"change with its commands, and runs nothing before you confirm. The file is not stored.",
		textLeadFsFilePassword: "The file names a new administrator without a password. Type one, or leave both fields empty and Qatlas Host makes " +
			"a random one, which it shows once. At the first login it must be changed.",
		textFieldFsFile: "Setup file",
		textHintFsFile:  "Paste the whole file. It stays hidden, because it may hold a password.",
		textFsFileOr: "Or press p and paste a setup file: Qatlas Host checks it, shows what it does and runs all of it after one " +
			"confirmation, as far as this login can.",
		textFsFileBad:    "The setup file cannot be read: %s",
		textFsFileUnused: "The setup file was not used: this login has no step of it to run. Follow the page, then give the file again.",
		textFsFileWaits:  "Your setup file waits: once you confirmed the change, Qatlas Host checks it and shows what follows.",
		textFsFileAgain: "To go on with your setup file in the new login, start sudo qhost setup --file <file> there or paste the file " +
			"again with p.",
		textFsFileNothing:     "Nothing of the file runs in this login.",
		textAskFsFile:         "Set up the host from the file?",
		textFsFileWhat:        "%d changes run one after another without another question. If one fails, the rest stops and the page shows the host as it is.",
		textFsFileEntries:     "What the file asks for:",
		textFsFileEntry:       "- %s: %s",
		textFsFileEntryName:   "Entry %s",
		textFsFileWay:         "→ %s",
		textFsFileHasPassword: "The file holds the password of the administrator in plain text. Qatlas Host sets it and keeps it nowhere. Delete it from your local file.",
		textFsFileChanges:     "The changes, in this order:",
		textFsFileStep:        "%d. %s",
		textFsFileAreas:       "Afterwards, the parts of Qatlas Host:",
		textFsFileLater:       "The rest runs from a new login: the page says which. Give the file there again.",
		textFsFileStillOpen:   "Not done by the setup file, and where to do it:",
		textFsEntryRuns:       "runs",
		textFsEntryDone:       "done already",
		textFsEntryNoFit:      "does not fit",
		textFsEntryElsewhere:  "not part of the setup",
		textFsEntrySkipped:    "skipped",
		textFsWaySetup:        "%s: Security > First setup",
		textFsWayRecipes:      "Other recipes: Software > Recipes",
	}
}

func firstSetupFileGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFsFile:           "Einrichtungsdatei",
		textTitleFsFile:         "Einrichtung aus einer Datei",
		textTitleFsFilePassword: "Passwort des neuen Administrators",
		textLeadFsFile: "Füge deine Einrichtungsdatei ein, wie qhost profile template sie ausgibt. Qatlas Host prüft sie, zeigt je Eintrag, was passt, " +
			"und jede Änderung mit ihren Befehlen, und führt nichts aus, bevor du bestätigst. Die Datei wird nicht gespeichert.",
		textLeadFsFilePassword: "Die Datei nennt einen neuen Administrator ohne Passwort. Gib eines ein, oder lass beide Felder leer, dann erzeugt " +
			"Qatlas Host ein zufälliges und zeigt es einmal an. Bei der ersten Anmeldung muss es geändert werden.",
		textFieldFsFile: "Einrichtungsdatei",
		textHintFsFile:  "Füge die ganze Datei ein. Sie bleibt verborgen, weil sie ein Passwort enthalten kann.",
		textFsFileOr: "Oder drücke p und füge eine Einrichtungsdatei ein: Qatlas Host prüft sie, zeigt, was sie tut, und führt nach einer " +
			"Bestätigung alles aus, soweit es in dieser Anmeldung geht.",
		textFsFileBad:    "Die Einrichtungsdatei kann nicht gelesen werden: %s",
		textFsFileUnused: "Die Einrichtungsdatei wurde nicht verwendet: In dieser Anmeldung ist kein Schritt aus ihr auszuführen. Folge der Seite und gib die Datei danach erneut an.",
		textFsFileWaits:  "Deine Einrichtungsdatei wartet: Sobald du die Änderung bestätigt hast, prüft Qatlas Host sie und zeigt, was folgt.",
		textFsFileAgain: "Um mit deiner Einrichtungsdatei in der neuen Anmeldung weiterzumachen, starte dort sudo qhost setup --file <Datei> " +
			"oder füge die Datei mit p erneut ein.",
		textFsFileNothing:     "In dieser Anmeldung läuft nichts aus der Datei.",
		textAskFsFile:         "Den Host aus der Datei einrichten?",
		textFsFileWhat:        "%d Änderungen laufen nacheinander ohne weitere Rückfrage. Schlägt eine fehl, stoppt der Rest, und die Seite zeigt den Host, wie er ist.",
		textFsFileEntries:     "Was die Datei verlangt:",
		textFsFileEntry:       "- %s: %s",
		textFsFileEntryName:   "Eintrag %s",
		textFsFileWay:         "→ %s",
		textFsFileHasPassword: "Die Datei enthält das Passwort des Administrators im Klartext. Qatlas Host setzt es und speichert es nirgends. Lösche es aus deiner lokalen Datei.",
		textFsFileChanges:     "Die Änderungen in dieser Reihenfolge:",
		textFsFileStep:        "%d. %s",
		textFsFileAreas:       "Danach die Bereiche von Qatlas Host:",
		textFsFileLater:       "Der Rest läuft aus einer neuen Anmeldung, die Seite sagt, aus welcher. Gib die Datei dort erneut an.",
		textFsFileStillOpen:   "Nicht durch die Einrichtungsdatei erledigt, und wo du es erledigst:",
		textFsEntryRuns:       "läuft",
		textFsEntryDone:       "schon erledigt",
		textFsEntryNoFit:      "passt nicht",
		textFsEntryElsewhere:  "nicht Teil der Einrichtung",
		textFsEntrySkipped:    "übersprungen",
		textFsWaySetup:        "%s: Sicherheit > Ersteinrichtung",
		textFsWayRecipes:      "Weitere Rezepte: Software > Rezepte",
	}
}
