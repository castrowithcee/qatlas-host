package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of listing and restoring the files of a snapshot, on the regular backup page.
const (
	textKeyBkBrowse    kittui.TextID = "key.bkbrowse"
	textKeyBkRestore   kittui.TextID = "key.bkrestore"
	textTitleBkRestore kittui.TextID = "title.bkrestore"
	textLeadBkRestore  kittui.TextID = "bkr.leadrestore"
	textFieldBkrPath   kittui.TextID = "bkr.fieldpath"
	textHintBkrPath    kittui.TextID = "bkr.hintpath"
	textFieldBkrTo     kittui.TextID = "bkr.fieldto"
	textHintBkrTo      kittui.TextID = "bkr.hintto"
	textAskBkBrowse    kittui.TextID = "bkr.askbrowse"
	textWhatBkBrowse   kittui.TextID = "bkr.whatbrowse"
	textAskBkRestore   kittui.TextID = "bkr.askrestore"
	textWhatBkRestore  kittui.TextID = "bkr.whatrestore"
	textBkrPlaceOld    kittui.TextID = "bkr.placeold"
	textBkrPlaceBelow  kittui.TextID = "bkr.placebelow"
)

// init adds the texts to those of the page, so the page has one source for its texts.
func init() {
	for id, p := range backupRestoreTexts {
		backupRegularTexts[id] = p
	}
}

var backupRestoreTexts = map[kittui.TextID][2]string{
	textKeyBkBrowse:    {"browse", "durchsuchen"},
	textKeyBkRestore:   {"restore files", "zurückholen"},
	textTitleBkRestore: {"Restore from the snapshot %s", "Aus dem Stand %s wiederherstellen"},
	textLeadBkRestore: {
		"Name a file or folder of the snapshot with its full path, such as /etc/hosts or /srv/app, and where it comes back: / puts it back to its old place, " +
			"a folder puts it below that folder with its full path. Browse the snapshot first to see the paths. " +
			"If the snapshot is from another server, the parts of /etc that depend on the old server do not come back to the old place, only into another folder.",
		"Nenne eine Datei oder einen Ordner des Stands mit vollem Pfad, etwa /etc/hosts oder /srv/app, und wohin sie zurückkommen: / stellt sie an den alten Ort, " +
			"ein Ordner legt sie darunter mit vollem Pfad ab. Durchsuche den Stand zuerst, um die Pfade zu sehen. " +
			"Stammt der Stand von einem anderen Server, kommen Teile von /etc, die am alten Server hängen, nicht an den alten Ort zurück, nur in einen anderen Ordner.",
	},
	textFieldBkrPath: {"Path in the snapshot", "Pfad im Stand"},
	textHintBkrPath:  {"absolute, without a wildcard", "absolut, ohne Platzhalter"},
	textFieldBkrTo:   {"Restore to", "Wiederherstellen nach"},
	textHintBkrTo:    {"/ for the old place, or a folder", "/ für den alten Ort oder ein Ordner"},
	textAskBkBrowse: {
		"List the files of the snapshot %s of the target %s?",
		"Die Dateien des Stands %s des Ziels %s auflisten?",
	},
	textWhatBkBrowse: {
		"The tool of the target opens the repository with its key as root and prints the files; they show in the terminal while it runs. Nothing is changed.",
		"Das Werkzeug des Ziels öffnet das Repository als root mit seinem Schlüssel und gibt die Dateien aus. Sie erscheinen im Terminal, während es läuft. Nichts wird verändert.",
	},
	textAskBkRestore: {
		"Restore %s from the snapshot %s of the target %s %s? What is there is overwritten.",
		"%s aus dem Stand %s des Ziels %s %s wiederherstellen? Was dort liegt, wird überschrieben.",
	},
	textWhatBkRestore: {
		"The path is first restored into a private folder and read again against the repository; only when it is all there and intact is it copied over what exists, with owner and mode of the snapshot. " +
			"Files that are not in the snapshot stay. The overwritten files are not kept: this cannot be undone.",
		"Der Pfad wird zuerst in einen privaten Ordner zurückgeholt und gegen das Repository erneut gelesen. Nur wenn alles da und unversehrt ist, wird er über das Vorhandene kopiert, mit Besitzer und Rechten des Stands. " +
			"Dateien, die nicht im Stand sind, bleiben. Die überschriebenen Dateien werden nicht aufbewahrt: Das lässt sich nicht rückgängig machen.",
	},
	textBkrPlaceOld:   {"to its old place", "an den alten Ort"},
	textBkrPlaceBelow: {"below %s", "unter %s"},
}
