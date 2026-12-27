package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of exporting a snapshot as an archive file and restoring from one, on the regular backup page.
const (
	textKeyBkExport           kittui.TextID = "key.bkexport"
	textKeyBkImport           kittui.TextID = "key.bkimport"
	textTitleBkExport         kittui.TextID = "title.bkexport"
	textTitleBkImport         kittui.TextID = "title.bkimport"
	textTitleBkImportPick     kittui.TextID = "title.bkimportpick"
	textLeadBkExport          kittui.TextID = "bkx.leadexport"
	textLeadBkImport          kittui.TextID = "bkx.leadimport"
	textLeadBkImportPick      kittui.TextID = "bkx.leadpick"
	textFieldBkxFile          kittui.TextID = "bkx.fieldfile"
	textHintBkxFile           kittui.TextID = "bkx.hintfile"
	textFieldBkxPath          kittui.TextID = "bkx.fieldpath"
	textHintBkxPath           kittui.TextID = "bkx.hintpath"
	textFieldBkiFile          kittui.TextID = "bkx.fieldimportfile"
	textHintBkiFile           kittui.TextID = "bkx.hintimportfile"
	textFieldBkiPath          kittui.TextID = "bkx.fieldpick"
	textHintBkiPath           kittui.TextID = "bkx.hintpick"
	textFieldBkiStack         kittui.TextID = "bkx.fieldstack"
	textHintBkiStack          kittui.TextID = "bkx.hintstack"
	textBkxWhatAll            kittui.TextID = "bkx.whatall"
	textBkiAll                kittui.TextID = "bkx.all"
	textBkiWhole              kittui.TextID = "bkx.whole"
	textBkiSummary            kittui.TextID = "bkx.summary"
	textAskBkExport           kittui.TextID = "bkx.askexport"
	textWhatBkExport          kittui.TextID = "bkx.whatexport"
	textAskBkImport           kittui.TextID = "bkx.askimport"
	textWhatBkImport          kittui.TextID = "bkx.whatimport"
	textAskBkImportStack      kittui.TextID = "bkx.askstack"
	textAskBkImportStackDumps kittui.TextID = "bkx.askstackdumps"
	textWhatBkImportStack     kittui.TextID = "bkx.whatstack"
)

func init() {
	for id, p := range backupArchiveTexts {
		backupRegularTexts[id] = p
	}
}

var backupArchiveTexts = map[kittui.TextID][2]string{
	textKeyBkExport:       {"export", "exportieren"},
	textKeyBkImport:       {"import file", "Datei einspielen"},
	textTitleBkExport:     {"Export the snapshot %s as an archive file", "Den Stand %s als Archivdatei exportieren"},
	textTitleBkImport:     {"Restore from an archive file", "Aus einer Archivdatei wiederherstellen"},
	textTitleBkImportPick: {"Restore from %s", "Wiederherstellen aus %s"},
	textLeadBkExport: {
		"Writes the snapshot, or one path of it, as a tar or zip file on this host. The suffix of the file chooses the format. The file is new, owned by you with the mode 0600, " +
			"and never replaces a file. It holds the files of the snapshot in plain, with the secrets of the host in them (keys, passwords, tokens): keep it private and delete it when it is no longer needed. " +
			"You fetch the file yourself, for example with scp. With borg, Qatlas Host makes the zip file from its tar stream. Hard links become symbolic links and zip keeps no owners.",
		"Schreibt den Stand oder einen Pfad daraus als tar- oder zip-Datei auf diesen Host, die Endung der Datei wählt das Format. Die Datei ist neu, gehört dir mit den Rechten 0600 " +
			"und ersetzt nie eine Datei. Sie enthält die Dateien des Stands im Klartext, auch die Geheimnisse des Hosts (Schlüssel, Passwörter, Tokens): Halte sie privat und lösche sie, wenn du sie nicht mehr brauchst. " +
			"Die Datei holst du selbst ab, etwa mit scp. Bei borg macht Qatlas Host die zip-Datei aus dem tar-Strom: Hardlinks werden zu symbolischen Links, und zip kennt keine Besitzer.",
	},
	textFieldBkxFile: {"File to write", "Zu schreibende Datei"},
	textHintBkxFile:  {"absolute path ending in .tar or .zip, not there yet", "absoluter Pfad mit Endung .tar oder .zip, noch nicht vorhanden"},
	textFieldBkxPath: {"Path in the snapshot", "Pfad im Stand"},
	textHintBkxPath:  {"a folder. Empty exports all of the snapshot", "ein Ordner. Leer exportiert den ganzen Stand"},
	textLeadBkImport: {
		"Name a tar or zip file on this host. You bring the file yourself, for example with scp. Qatlas Host checks all of it and shows what it holds before anything is restored. " +
			"A name that leads out of its folder, a device, a compressed archive or more data than the disk takes is refused.",
		"Nenne eine tar- oder zip-Datei auf diesem Host. Die Datei bringst du selbst mit, etwa mit scp. Qatlas Host prüft sie ganz und zeigt, was sie enthält, bevor etwas wiederhergestellt wird. " +
			"Ein Name, der aus seinem Ordner hinausführt, ein Gerät, ein komprimiertes Archiv oder mehr Daten, als auf die Platte passen, wird abgelehnt.",
	},
	textFieldBkiFile: {"Archive file", "Archivdatei"},
	textHintBkiFile:  {"absolute path of a .tar or .zip file", "absoluter Pfad einer .tar- oder .zip-Datei"},
	textBkiSummary: {
		"%s: %d files, %d folders, %d links, %d bytes",
		"%s: %d Dateien, %d Ordner, %d Links, %d Byte",
	},
	textLeadBkImportPick: {
		"The archive passed the check. Choose what comes back, as the archive names it (all of it only into a folder), and where: / puts it back to its old place, a folder puts it below that folder " +
			"with its full path. Or name a stack of the system engine or of a rootless engine, and choose the engine where several have it: its data folders, volumes and dumps then come back, as for a snapshot. " +
			"A tar file keeps owner and mode, a zip file has no owners, so its files belong to root. The command line lists every entry: qhost backup archive. " +
			"If the archive is from another server, the parts of /etc that depend on the old server do not come back to the old place, only into another folder.",
		"Das Archiv hat die Prüfung bestanden. Wähle, was zurückkommt, wie das Archiv es nennt (alles nur in einen Ordner), und wohin: / stellt es an den alten Ort, ein Ordner legt es darunter " +
			"mit vollem Pfad ab. Oder nenne einen Stack der System-Engine oder einer rootless Engine und wähle die Engine, wenn mehrere ihn haben: Dann kommen seine Datenordner, Volumes und Dumps zurück, wie bei einem Stand. " +
			"Eine tar-Datei behält Besitzer und Rechte, eine zip-Datei hat keine Besitzer, ihre Dateien gehören root. Die Kommandozeile listet jeden Eintrag: qhost backup archive. " +
			"Stammt das Archiv von einem anderen Server, kommen Teile von /etc, die am alten Server hängen, nicht an den alten Ort zurück, nur in einen anderen Ordner.",
	},
	textFieldBkiPath:  {"What to restore", "Was wiederhergestellt wird"},
	textHintBkiPath:   {"as the archive lists it", "wie das Archiv es auflistet"},
	textFieldBkiStack: {"Stack (instead)", "Stack (stattdessen)"},
	textHintBkiStack:  {"empty restores the choice above", "leer stellt die Auswahl oben wieder her"},
	textBkiAll:        {"/ (all of the archive, only into a folder)", "/ (das ganze Archiv, nur in einen Ordner)"},
	textBkiWhole:      {"all of the archive", "das ganze Archiv"},
	textBkxWhatAll:    {"all of it", "alles"},
	textAskBkExport: {
		"Export %s of the snapshot %s of the target %s into the new file %s?",
		"%s des Stands %s des Ziels %s in die neue Datei %s exportieren?",
	},
	textWhatBkExport: {
		"The file is written as root under a temporary name and put under its name only when complete, owned by you with the mode 0600. An existing file is never replaced. " +
			"It holds the secrets of the host in plain and stays until you delete it. Fetch it yourself, for example with scp.",
		"Die Datei wird als root unter einem vorläufigen Namen geschrieben und erst fertig unter ihren Namen gelegt, mit dir als Besitzer und den Rechten 0600. Eine vorhandene Datei wird nie ersetzt. " +
			"Sie enthält die Geheimnisse des Hosts im Klartext und bleibt, bis du sie löschst. Hole sie selbst ab, etwa mit scp.",
	},
	textAskBkImport: {
		"Restore %s from the archive file %s %s? What is there is overwritten.",
		"%s aus der Archivdatei %s %s wiederherstellen? Was dort liegt, wird überschrieben.",
	},
	textWhatBkImport: {
		"The archive is not trusted: it is checked again and unpacked into a private folder, where no entry may lie outside it and setuid bits are dropped. Only when it is all there is it copied over what exists. " +
			"Files that are not in the archive stay. The overwritten files are not kept: this cannot be undone.",
		"Dem Archiv wird nicht vertraut: Es wird erneut geprüft und in einen privaten Ordner entpackt, in dem kein Eintrag außerhalb liegen darf und setuid-Bits entfallen. Nur wenn alles da ist, wird es über das Vorhandene kopiert. " +
			"Dateien, die nicht im Archiv sind, bleiben. Die überschriebenen Dateien werden nicht aufbewahrt: Das lässt sich nicht rückgängig machen.",
	},
	textAskBkImportStack: {
		"Restore the stack %s from the archive file %s? The stack is stopped, and these folders and volumes are emptied and filled from the archive: %s.",
		"Den Stack %s aus der Archivdatei %s wiederherstellen? Der Stack wird gestoppt, und diese Ordner und Volumes werden geleert und aus dem Archiv gefüllt: %s.",
	},
	textAskBkImportStackDumps: {
		"Restore the stack %s from the archive file %s? The stack is stopped. It has no data folder and no volume of its own.",
		"Den Stack %s aus der Archivdatei %s wiederherstellen? Der Stack wird gestoppt. Er hat keinen Datenordner und kein eigenes Volume.",
	},
	textWhatBkImportStack: {
		"The archive is checked and unpacked into a private folder first. Only then does the stack stop. Its data now is not kept: this cannot be undone. " +
			"If a step after the stop fails, the stack stays stopped.",
		"Das Archiv wird zuerst geprüft und in einen privaten Ordner entpackt, erst dann stoppt der Stack. Seine jetzigen Daten werden nicht aufbewahrt: Das lässt sich nicht rückgängig machen. " +
			"Schlägt ein Schritt nach dem Stopp fehl, bleibt der Stack gestoppt.",
	},
}
