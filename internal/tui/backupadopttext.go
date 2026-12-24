package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of taking over a backup that was found, on the regular backup page.
const (
	textKeyBkAdopt         kittui.TextID = "key.bkadopt"
	textBkfNone            kittui.TextID = "bkf.none"
	textBkfIsOn            kittui.TextID = "bkf.ison"
	textBkfChoice          kittui.TextID = "bkf.choice"
	textTitleBkAdopt       kittui.TextID = "title.bkadopt"
	textTitleBkAdoptKey    kittui.TextID = "title.bkadoptkey"
	textLeadBkAdopt        kittui.TextID = "bkf.leadadopt"
	textLeadBkAdoptKey     kittui.TextID = "bkf.leadkey"
	textFieldBkfFound      kittui.TextID = "bkf.fieldfound"
	textHintBkfFound       kittui.TextID = "bkf.hintfound"
	textFieldBkfKey        kittui.TextID = "bkf.fieldkey"
	textHintBkfKey         kittui.TextID = "bkf.hintkey"
	textProblemBkfChoose   kittui.TextID = "bkf.choose"
	textProblemBkfBorgKind kittui.TextID = "bkf.borgkind"
	textAskBkAdopt         kittui.TextID = "bkf.askadopt"
	textNoteBkAdopt        kittui.TextID = "bkf.noteadopt"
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
		"The regular backup of Qatlas Host is on. Switch it off first. A backup is taken over only while it is off.",
		"Das regelmäßige Backup von Qatlas Host ist an. Schalte es zuerst aus. Ein Backup wird nur übernommen, solange es aus ist.",
	},
	textBkfChoice:    {"%s: %s, started by %s %s", "%s: %s, gestartet über %s %s"},
	textTitleBkAdopt: {"Take over a backup", "Backup übernehmen"},
	textLeadBkAdopt: {
		"Choose a backup that was found and name the backup target it becomes. Then you say where its repository is and type its key. " +
			"The target keeps the tool of the backup: borg for borg and borgmatic, which reaches only a folder on this host or an SSH server.",
		"Wähle ein gefundenes Backup und gib dem Backup-Ziel, das es wird, einen Namen. Dann sagst du, wo sein Repository liegt, und tippst seinen Schlüssel. " +
			"Das Ziel behält das Werkzeug des Backups: borg bei borg und borgmatic, das nur einen Ordner auf diesem Host oder einen SSH-Server erreicht.",
	},
	textFieldBkfFound:    {"Backup", "Backup"},
	textHintBkfFound:     {"one of the backups found above", "eines der oben gefundenen Backups"},
	textProblemBkfChoose: {"Choose one of the backups that were found.", "Wähle eines der gefundenen Backups."},
	textProblemBkfBorgKind: {
		"A backup with borg is taken over by a folder on this host or an SSH server (SFTP), where its repository lies.",
		"Ein Backup mit borg wird von einem Ordner auf diesem Host oder einem SSH-Server (SFTP) übernommen, wo sein Repository liegt.",
	},
	textTitleBkAdoptKey: {"Key of the backup %s", "Schlüssel des Backups %s"},
	textLeadBkAdoptKey: {
		"Type the key (password, for borg the passphrase) the repository has used so far. Qatlas Host checks it against the repository, keeps it encrypted on this host and never shows it. " +
			"A borg repository must keep its key inside (repokey). One with a key file or without encryption cannot be taken over.",
		"Tippe den Schlüssel (das Passwort, bei borg die Passphrase), den das Repository bisher benutzt. Qatlas Host prüft ihn am Repository, legt ihn verschlüsselt auf diesem Host ab und zeigt ihn nie an. " +
			"Ein borg-Repository muss seinen Schlüssel in sich tragen (repokey). Eines mit Schlüsseldatei oder ohne Verschlüsselung lässt sich nicht übernehmen.",
	},
	textFieldBkfKey: {"Key", "Schlüssel"},
	textHintBkfKey:  {"the password or passphrase of the repository", "das Passwort oder die Passphrase des Repositorys"},
	textAskBkAdopt: {
		"Take over the backup %s (%s, started by %s %s) as the backup target %s at %s, run at %s?",
		"Das Backup %s (%s, gestartet über %s %s) als Backup-Ziel %s unter %s übernehmen, ausgeführt zur Zeit %s?",
	},
	textNoteBkAdopt: {
		"From then on Qatlas Host backs up its standard scope to this repository. The snapshots in it stay. What started the old backup is switched off, not deleted: " +
			"'sudo qhost host undo' starts it again.",
		"Danach sichert Qatlas Host den Standardumfang in dieses Repository, die vorhandenen Stände bleiben. Was das alte Backup gestartet hat, wird abgeschaltet, nicht gelöscht. " +
			"'sudo qhost host undo' schaltet es wieder ein.",
	},
}
