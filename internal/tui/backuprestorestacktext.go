package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of restoring a stack from a snapshot, on the regular backup page.
const (
	textKeyBkRestoreStack      kittui.TextID = "key.bkrestack"
	textTitleBkRestoreStack    kittui.TextID = "title.bkrestack"
	textLeadBkRestoreStack     kittui.TextID = "bkr.leadstack"
	textFieldBkrStack          kittui.TextID = "bkr.fieldstack"
	textHintBkrStack           kittui.TextID = "bkr.hintstack"
	textAskBkRestoreStack      kittui.TextID = "bkr.askstack"
	textWhatBkRestoreStack     kittui.TextID = "bkr.whatstack"
	textBkrStackVolume         kittui.TextID = "bkr.stackvolume"
	textBkrStackDump           kittui.TextID = "bkr.stackdump"
	textBkrStackDumps          kittui.TextID = "bkr.stackdumps"
	textBkrStackNoDumpCommand  kittui.TextID = "bkr.stacknodumpcmd"
	textBkrStackNoDumpStop     kittui.TextID = "bkr.stacknodumpstop"
	textBkrStackNoDumpFiles    kittui.TextID = "bkr.stacknodumpfiles"
	textBkrStackUnavailable    kittui.TextID = "bkr.stackunavailable"
	textBkrStackNoService      kittui.TextID = "bkr.stacknoservice"
	textBkrStackNoAnswer       kittui.TextID = "bkr.stacknoanswer"
	textAskBkRestoreStackDumps kittui.TextID = "bkr.askstackdumps"
	textBkrStackAnonymous      kittui.TextID = "bkr.stackanonymous"
)

func init() {
	for id, p := range backupRestoreStackTexts {
		backupRegularTexts[id] = p
	}
}

var backupRestoreStackTexts = map[kittui.TextID][2]string{
	textKeyBkRestoreStack:   {"restore stack", "Stack zurückholen"},
	textTitleBkRestoreStack: {"Restore a stack from the snapshot %s", "Einen Stack aus dem Stand %s wiederherstellen"},
	textLeadBkRestoreStack: {
		"Name a stack of the system engine or of a rootless engine. Where several engines have the name, choose the engine. Qatlas Host asks its deploy service for its data folders, its volumes and its databases and shows them before anything happens. " +
			"The stack is stopped while its data comes back and started and checked afterwards.",
		"Nenne einen Stack der System-Engine oder einer rootless Engine. Haben mehrere Engines den Namen, wähle die Engine. Qatlas Host fragt seinen Deploy-Dienst nach seinen Datenordnern, Volumes und Datenbanken und zeigt sie, bevor etwas geschieht. " +
			"Der Stack wird gestoppt, während seine Daten zurückkommen, und danach gestartet und geprüft.",
	},
	textFieldBkrStack: {"Stack", "Stack"},
	textHintBkrStack:  {"name as the stack list shows it", "Name wie in der Liste der Stacks"},
	textAskBkRestoreStack: {
		"Restore the stack %s from the snapshot %s of the target %s? The stack is stopped, and these folders and volumes are emptied and filled from the snapshot: %s.",
		"Den Stack %s aus dem Stand %s des Ziels %s wiederherstellen? Der Stack wird gestoppt, und diese Ordner und Volumes werden geleert und aus dem Stand gefüllt: %s.",
	},
	textWhatBkRestoreStack: {
		"Everything is first restored into a private folder and checked. Only then does the stack stop. Its data now is not kept: this cannot be undone. " +
			"If a step after the stop fails, the stack stays stopped.",
		"Alles wird zuerst in einen privaten Ordner zurückgeholt und geprüft, erst dann stoppt der Stack. Seine jetzigen Daten werden nicht aufbewahrt: Das lässt sich nicht rückgängig machen. " +
			"Schlägt ein Schritt nach dem Stopp fehl, bleibt der Stack gestoppt.",
	},
	textBkrStackVolume: {"the volume %s", "das Volume %s"},
	textBkrStackDump:   {"%s in %s", "%s in %s"},
	textBkrStackDumps: {
		"Then the dumps of these databases are loaded: %s.",
		"Danach werden die Dumps dieser Datenbanken eingespielt: %s.",
	},
	textBkrStackNoDumpCommand: {
		"The stack saves its database with its own command, so there is no dump: the folders and volumes bring its data back.",
		"Der Stack sichert seine Datenbank mit eigenem Befehl, darum gibt es keinen Dump: Die Ordner und Volumes bringen seine Daten zurück.",
	},
	textBkrStackNoDumpStop: {
		"The stack is stopped for its backup, so there is no dump: the folders and volumes bring its data back.",
		"Der Stack wird für sein Backup gestoppt, darum gibt es keinen Dump: Die Ordner und Volumes bringen seine Daten zurück.",
	},
	textBkrStackNoDumpFiles: {
		"Qatlas Host knows no database of the stack, so there is no dump: the folders and volumes bring its data back.",
		"Qatlas Host kennt keine Datenbank des Stacks, darum gibt es keinen Dump: Die Ordner und Volumes bringen seine Daten zurück.",
	},
	textAskBkRestoreStackDumps: {
		"Restore the stack %s from the snapshot %s of the target %s? The stack is stopped. It has no data folder and no volume of its own.",
		"Den Stack %s aus dem Stand %s des Ziels %s wiederherstellen? Der Stack wird gestoppt. Er hat keinen Datenordner und kein eigenes Volume.",
	},
	textBkrStackAnonymous: {
		"Its anonymous volumes are not restored, since their names change with their containers.",
		"Seine anonymen Volumes werden nicht wiederhergestellt, weil ihre Namen mit ihren Containern wechseln.",
	},
	textBkrStackNoService: {
		"A stack cannot be restored yet: the deploy service is not set up. Set it up under Deployment first.",
		"Ein Stack lässt sich noch nicht wiederherstellen: Der Deploy-Dienst ist nicht eingerichtet. Richte ihn zuerst unter Deployment ein.",
	},
	textBkrStackNoAnswer: {
		"A stack cannot be restored now: the deploy service does not answer. Open the doctor (:doctor) to see why.",
		"Ein Stack lässt sich jetzt nicht wiederherstellen: Der Deploy-Dienst antwortet nicht. Öffne den Doctor (:doctor), um den Grund zu sehen.",
	},
	textBkrStackUnavailable: {
		"The deploy service cannot name the parts of a stack here.",
		"Der Deploy-Dienst kann die Teile eines Stacks hier nicht nennen.",
	},
}
