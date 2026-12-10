package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of taking over a backup that was found, on the regular backup page.
const (
	textKeyBkAdopt       kittui.TextID = "key.bkadopt"
	textBkfNone          kittui.TextID = "bkf.none"
	textBkfIsOn          kittui.TextID = "bkf.ison"
	textBkfChoice        kittui.TextID = "bkf.choice"
	textTitleBkAdopt     kittui.TextID = "title.bkadopt"
	textTitleBkAdoptKey  kittui.TextID = "title.bkadoptkey"
	textLeadBkAdopt      kittui.TextID = "bkf.leadadopt"
	textLeadBkAdoptKey   kittui.TextID = "bkf.leadkey"
	textFieldBkfFound    kittui.TextID = "bkf.fieldfound"
	textHintBkfFound     kittui.TextID = "bkf.hintfound"
	textFieldBkfKey      kittui.TextID = "bkf.fieldkey"
	textHintBkfKey       kittui.TextID = "bkf.hintkey"
	textProblemBkfNotYet kittui.TextID = "bkf.notyet"
	textAskBkAdopt       kittui.TextID = "bkf.askadopt"
	textNoteBkAdopt      kittui.TextID = "bkf.noteadopt"
)

// init adds the texts to those of the page, so the page has one source for its texts.
func init() {
	for id, p := range backupAdoptTexts {
		backupRegularTexts[id] = p
	}
}

var backupAdoptTexts = map[kittui.TextID][2]string{
	textKeyBkAdopt: {"take over", "übernehmen"},
	textBkfNone:    {"No other backup was found to take over.", "Es wurde kein anderes Backup zum Übernehmen gefunden."},
	textBkfIsOn: {
		"The regular backup of qhost is on. Switch it off first; a backup is taken over only while it is off.",
		"Das regelmäßige Backup von qhost ist an. Schalte es zuerst aus. Ein Backup wird nur übernommen, solange es aus ist.",
	},
	textBkfChoice:    {"%s: %s, started by %s %s", "%s: %s, gestartet über %s %s"},
	textTitleBkAdopt: {"Take over a backup", "Backup übernehmen"},
	textLeadBkAdopt: {
		"Choose a backup that was found and name the backup target it becomes. Then you say where its repository is and type its key. " +
			"Only backups with restic or resticprofile can be taken over so far; backups with borg or borgmatic stay as they are.",
		"Wähle ein gefundenes Backup und gib dem Backup-Ziel, das es wird, einen Namen. Dann sagst du, wo sein Repository liegt, und tippst seinen Schlüssel. " +
			"Bisher lassen sich nur Backups mit restic oder resticprofile übernehmen. Backups mit borg oder borgmatic bleiben, wie sie sind.",
	},
	textFieldBkfFound: {"Backup", "Backup"},
	textHintBkfFound:  {"one of the backups found above", "eines der oben gefundenen Backups"},
	textProblemBkfNotYet: {
		"This backup cannot be taken over yet: qhost runs restic only. It stays as it is.",
		"Dieses Backup lässt sich noch nicht übernehmen: qhost führt nur restic. Es bleibt, wie es ist.",
	},
	textTitleBkAdoptKey: {"Key of the backup %s", "Schlüssel des Backups %s"},
	textLeadBkAdoptKey: {
		"Type the key (password) the repository has used so far. qhost checks it against the repository, keeps it encrypted on this host and never shows it.",
		"Tippe den Schlüssel (das Passwort), den das Repository bisher benutzt. qhost prüft ihn am Repository, legt ihn verschlüsselt auf diesem Host ab und zeigt ihn nie an.",
	},
	textFieldBkfKey: {"Key", "Schlüssel"},
	textHintBkfKey:  {"the password of the repository", "das Passwort des Repositorys"},
	textAskBkAdopt: {
		"Take over the backup %s (%s, started by %s %s) as the backup target %s at %s, run at %s?",
		"Das Backup %s (%s, gestartet über %s %s) als Backup-Ziel %s unter %s übernehmen, ausgeführt zur Zeit %s?",
	},
	textNoteBkAdopt: {
		"From then on qhost backs up its standard scope to this repository; the snapshots in it stay. What started the old backup is switched off, not deleted: " +
			"'sudo qhost host undo' starts it again.",
		"Danach sichert qhost den Standardumfang in dieses Repository, die vorhandenen Stände bleiben. Was das alte Backup gestartet hat, wird abgeschaltet, nicht gelöscht. " +
			"'sudo qhost host undo' schaltet es wieder ein.",
	},
}
