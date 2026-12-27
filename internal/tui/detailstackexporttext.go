package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of exporting a stack from its detail.
const (
	textKeyStackExport         kittui.TextID = "key.stackexport"
	textTitleStackExport       kittui.TextID = "title.stackexport"
	textTitleStackExportKey    kittui.TextID = "title.stackexportkey"
	textLeadStackExport        kittui.TextID = "stackexport.lead"
	textLeadStackExportKey     kittui.TextID = "stackexport.leadkey"
	textFieldExportFile        kittui.TextID = "stackexport.fieldfile"
	textHintExportFile         kittui.TextID = "stackexport.hintfile"
	textFieldExportHow         kittui.TextID = "stackexport.fieldhow"
	textHintExportHow          kittui.TextID = "stackexport.hinthow"
	textExportChoiceStop       kittui.TextID = "stackexport.choicestop"
	textExportChoiceKeep       kittui.TextID = "stackexport.choicekeep"
	textFieldExportPassphrase  kittui.TextID = "stackexport.fieldpass"
	textProblemExportConfirm   kittui.TextID = "stackexport.problemconfirm"
	textExportNoService        kittui.TextID = "stackexport.noservice"
	textExportNoCheck          kittui.TextID = "stackexport.nocheck"
	textExportBlocked          kittui.TextID = "stackexport.blocked"
	textExportUnclear          kittui.TextID = "stackexport.unclear"
	textExportSeeCheck         kittui.TextID = "stackexport.seecheck"
	textAskStackExport         kittui.TextID = "stackexport.ask"
	textAskStackExportStop     kittui.TextID = "stackexport.askstop"
	textAskStackExportKeep     kittui.TextID = "stackexport.askkeep"
	textAskStackExportRootless kittui.TextID = "stackexport.askrootless"
	textWhatStackExport        kittui.TextID = "stackexport.what"
	textDoneStackExportStop    kittui.TextID = "stackexport.donestop"
	textDoneStackExportKeep    kittui.TextID = "stackexport.donekeep"
)

var stackExportTexts = map[kittui.TextID][2]string{
	textKeyStackExport:      {"export", "Export"},
	textTitleStackExport:    {"Export the stack %s", "Den Stack %s exportieren"},
	textTitleStackExportKey: {"Passphrase of the archive of %s", "Passphrase des Archivs von %s"},
	textLeadStackExport: {
		"The stack is written into one new file, to move it to another host. The file holds the stack folder with its secrets, its data, its volumes and a fresh dump of its databases, " +
			"and is encrypted with a passphrase that Qatlas Host shows you next. A stack of a rootless engine goes only into a rootless engine of the other host. Bring the file to the other host yourself, for example with scp.",
		"Der Stack wird in eine neue Datei geschrieben, um ihn auf einen anderen Host zu ziehen. Die Datei enthält den Stack-Ordner mit seinen Geheimnissen, seine Daten, seine Volumes " +
			"und einen frischen Dump seiner Datenbanken und wird mit einer Passphrase verschlüsselt, die Qatlas Host dir als Nächstes zeigt. Ein Stack einer rootless Engine geht nur in eine rootless Engine des anderen Hosts. Bring die Datei selbst auf den anderen Host, zum Beispiel mit scp.",
	},
	textFieldExportFile: {"File", "Datei"},
	textHintExportFile: {
		"Absolute path of a new file that ends in .tar.age.",
		"Absoluter Pfad einer neuen Datei, die auf .tar.age endet.",
	},
	textFieldExportHow: {"While exporting", "Während des Exports"},
	textHintExportHow: {
		"Stopping keeps files and databases consistent. Keeping it running does not.",
		"Anhalten hält Dateien und Datenbanken zusammenpassend, Weiterlaufen nicht.",
	},
	textExportChoiceStop:      {"Stop the stack (recommended)", "Stack anhalten (empfohlen)"},
	textExportChoiceKeep:      {"Keep the stack running", "Stack laufen lassen"},
	textFieldExportPassphrase: {"Passphrase", "Passphrase"},
	textLeadStackExportKey: {
		"Save this passphrase now, away from the file: in a password manager or on paper. Without it nobody can open the archive, " +
			"and Qatlas Host keeps it nowhere and cannot show it again. Type its last group to confirm that you saved it. Only then is the stack exported.",
		"Sichere diese Passphrase jetzt getrennt von der Datei: in einem Passwortmanager oder auf Papier. Ohne sie kann niemand das Archiv öffnen, " +
			"und Qatlas Host behält sie nirgends und kann sie nicht erneut zeigen. Tippe ihre letzte Gruppe ab, um zu bestätigen, dass du sie gesichert hast. Erst dann wird der Stack exportiert.",
	},
	textProblemExportConfirm: {
		"This is not the last group of the passphrase. Check what you saved.",
		"Das ist nicht die letzte Gruppe der Passphrase. Prüfe, was du gesichert hast.",
	},
	textExportNoService: {
		"A stack can be exported only while the deploy service answers.",
		"Ein Stack lässt sich nur exportieren, solange der Deploy-Dienst antwortet.",
	},
	textAskStackExportRootless: {
		"It runs in the rootless engine %s: the archive names the range of its user and group IDs, every file must belong to it, and the archive goes only into a rootless engine of the other host.",
		"Er läuft in der rootless Engine %s: Das Archiv nennt den Bereich ihrer Benutzer- und Gruppen-IDs, jede Datei muss dazu gehören, und das Archiv geht nur in eine rootless Engine des anderen Hosts.",
	},
	textExportNoCheck: {
		"The stack could not be checked for the move: %s",
		"Der Stack ließ sich nicht für den Umzug prüfen: %s",
	},
	textExportBlocked: {
		"The stack cannot be exported: %s",
		"Der Stack lässt sich nicht exportieren: %s",
	},
	textExportUnclear: {
		"It is not clear yet whether the stack can be exported: a part that can hide a block could not be checked.",
		"Es ist noch unklar, ob sich der Stack exportieren lässt: Ein Teil, in dem sich eine Sperre verbergen kann, ließ sich nicht prüfen.",
	},
	textExportSeeCheck: {
		"Nothing was changed and no passphrase was made. The move check of the stack shows what to do.",
		"Nichts wurde geändert, und es wurde keine Passphrase erzeugt. Die Umzugsprüfung des Stacks zeigt, was zu tun ist.",
	},
	textAskStackExport: {
		"Export the stack %s into the new file %s?",
		"Den Stack %s in die neue Datei %s exportieren?",
	},
	textAskStackExportStop: {
		"The stack is stopped for it, its databases are dumped, and it stays stopped afterwards.",
		"Der Stack wird dafür angehalten, seine Datenbanken werden als Dump gesichert, und er bleibt danach gestoppt.",
	},
	textAskStackExportKeep: {
		"The stack keeps running, so the files in the archive need not fit together. Its databases are dumped.",
		"Der Stack läuft weiter, darum passen die Dateien im Archiv nicht unbedingt zusammen. Seine Datenbanken werden als Dump gesichert.",
	},
	textWhatStackExport: {
		"The file is new and stays where it is: delete it by hand when you no longer need it. It holds the secrets and the data of the stack, and only the passphrase protects it. " +
			"If the export fails, the stack starts again when it ran before.",
		"Die Datei ist neu und bleibt, wo sie ist: Lösche sie von Hand, wenn du sie nicht mehr brauchst. Sie enthält die Geheimnisse und die Daten des Stacks, und nur die Passphrase schützt sie. " +
			"Schlägt der Export fehl, startet der Stack wieder, wenn er vorher lief.",
	},
	textDoneStackExportStop: {
		"The file %s is ready and belongs on the other host now, for example copied with scp. Keep the passphrase apart from it. The stack %s stays stopped: start it again with 'sudo qhost stack start %[2]s' if it should run here.",
		"Die Datei %s ist fertig und gehört jetzt auf den anderen Host, zum Beispiel mit scp kopiert. Bewahre die Passphrase getrennt davon auf. Der Stack %s bleibt gestoppt: Starte ihn mit 'sudo qhost stack start %[2]s' wieder, wenn er hier laufen soll.",
	},
	textDoneStackExportKeep: {
		"The file %s is ready and belongs on the other host now, for example copied with scp. Keep the passphrase apart from it. The stack %s kept running.",
		"Die Datei %s ist fertig und gehört jetzt auf den anderen Host, zum Beispiel mit scp kopiert. Bewahre die Passphrase getrennt davon auf. Der Stack %s lief weiter.",
	},
}

func stackExportEnglish() map[kittui.TextID]string { return pickTexts(stackExportTexts, 0) }
func stackExportGerman() map[kittui.TextID]string  { return pickTexts(stackExportTexts, 1) }
