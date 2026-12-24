package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of a target with a repository that exists and of the snapshots read from a target.
const (
	textFieldBkRepo       kittui.TextID = "bk.fieldrepo"
	textHintBkRepo        kittui.TextID = "bk.hintrepo"
	textBkRepoNew         kittui.TextID = "bk.reponew"
	textBkRepoExisting    kittui.TextID = "bk.repoexisting"
	textTitleBkAttachKey  kittui.TextID = "title.bkattachkey"
	textLeadBkAttachKey   kittui.TextID = "bk.leadattachkey"
	textHintBkAttachKey   kittui.TextID = "bk.hintattachkey"
	textAskBkAttach       kittui.TextID = "bk.askattach"
	textNoteBkAttach      kittui.TextID = "bk.noteattach"
	textKeyBkSnapshots    kittui.TextID = "key.bksnapshots"
	textTitleBkSnapshots  kittui.TextID = "title.bksnapshots"
	textAskBkSnapshots    kittui.TextID = "bk.asksnapshots"
	textWhatBkSnapshots   kittui.TextID = "bk.whatsnapshots"
	textBkSnapshotsFailed kittui.TextID = "bk.snapshotsfailed"
	textBkSnapshotsOf     kittui.TextID = "bk.snapshotsof"
	textBkOtherHosts      kittui.TextID = "bk.otherhosts"
	textColBkrHost        kittui.TextID = "bkr.colhost"
)

var backupExistingTexts = map[kittui.TextID][2]string{
	textFieldBkRepo: {"Repository", "Repository"},
	textHintBkRepo: {
		"Create a new one, or use one that Qatlas Host made before, for example on a host that was lost. That needs its key.",
		"Ein neues anlegen oder eines benutzen, das Qatlas Host früher angelegt hat, etwa auf einem verlorenen Host. Dafür brauchst du seinen Schlüssel.",
	},
	textBkRepoNew:        {"create a new one", "neu anlegen"},
	textBkRepoExisting:   {"use an existing one", "vorhandenes benutzen"},
	textTitleBkAttachKey: {"Key of the repository of %s", "Schlüssel des Repositorys von %s"},
	textLeadBkAttachKey: {
		"Type the key of the backups you saved when the repository was made. Qatlas Host opens the repository with it, keeps it encrypted on this host and never shows it here. " +
			"If it does not fit, nothing is set up.",
		"Tippe den Schlüssel der Backups, den du beim Anlegen des Repositorys gesichert hast. Qatlas Host öffnet das Repository damit, legt ihn verschlüsselt auf diesem Host ab und zeigt ihn hier nie an. " +
			"Passt er nicht, wird nichts eingerichtet.",
	},
	textHintBkAttachKey: {"the key with all its groups and dashes", "der Schlüssel mit allen Gruppen und Bindestrichen"},
	textAskBkAttach: {
		"Set up the backup target %s with the repository that exists at %s: open it with the key you typed and keep its key and access encrypted on this host.",
		"Das Backup-Ziel %s mit dem vorhandenen Repository unter %s einrichten: es mit dem eingegebenen Schlüssel öffnen und Schlüssel und Zugang verschlüsselt auf diesem Host ablegen.",
	},
	textNoteBkAttach: {
		"Nothing in the repository changes, and the regular backup is not switched on. Then Qatlas Host reads its snapshots and shows them.",
		"Im Repository ändert sich nichts, und das regelmäßige Backup wird nicht eingeschaltet. Danach liest Qatlas Host seine Stände und zeigt sie.",
	},
	textKeyBkSnapshots:   {"snapshots", "Stände"},
	textTitleBkSnapshots: {"Snapshots of a target", "Stände eines Ziels"},
	textAskBkSnapshots:   {"Read the snapshots of the target %s?", "Die Stände des Ziels %s lesen?"},
	textWhatBkSnapshots: {
		"sudo asks for your password, then the repository is opened with its key and only read. The page Regular backup lists the snapshots of every host in it, to browse and restore.",
		"sudo fragt nach deinem Passwort, dann wird das Repository mit seinem Schlüssel geöffnet und nur gelesen. Die Seite des regelmäßigen Backups listet die Stände aller Hosts darin, zum Durchsuchen und Wiederherstellen.",
	},
	textBkSnapshotsFailed: {"The snapshots of the target %s could not be read.", "Die Stände des Ziels %s ließen sich nicht lesen."},
	textBkSnapshotsOf: {
		"Snapshots in the repository of the target %s, read at %s. Reloading the page shows those of the regular backup again.",
		"Stände im Repository des Ziels %s, gelesen um %s. Neu laden zeigt wieder die des regelmäßigen Backups.",
	},
	textBkOtherHosts: {
		"The repository also holds snapshots of other hosts: %s. Each host removes and checks only its own. Let the hosts save at different times, or one can make the backup of another fail.",
		"Das Repository enthält auch Stände anderer Hosts: %s. Jeder Host entfernt und prüft nur seine eigenen. Lass die Hosts zu verschiedenen Zeiten sichern, sonst kann einer das Backup eines anderen scheitern lassen.",
	},
	textColBkrHost: {"Host", "Host"},
}
