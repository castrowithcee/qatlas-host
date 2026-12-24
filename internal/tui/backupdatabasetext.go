package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the way a stack has its data saved consistently.
const (
	textFieldBackupDatabase    kittui.TextID = "field.backupdatabase"
	textHintBackupDatabase     kittui.TextID = "hint.backupdatabase"
	textDatabaseNone           kittui.TextID = "database.none"
	textDatabaseCommand        kittui.TextID = "database.command"
	textDatabaseStop           kittui.TextID = "database.stop"
	textProblemDatabaseCommand kittui.TextID = "problem.databasecommand"
	textDumpWayDump            kittui.TextID = "dump.waydump"
	textDumpWayCommand         kittui.TextID = "dump.waycommand"
	textDumpWayStop            kittui.TextID = "dump.waystop"
	textDumpWayFiles           kittui.TextID = "dump.wayfiles"
	textDumpLastSaved          kittui.TextID = "dump.lastsaved"
	textDumpLastSkipped        kittui.TextID = "dump.lastskipped"
	textDumpLastFailed         kittui.TextID = "dump.lastfailed"
	textDumpLastNone           kittui.TextID = "dump.lastnone"
	textDumpDowntime           kittui.TextID = "dump.downtime"
)

func backupDatabaseEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldBackupDatabase: "Other database",
		textHintBackupDatabase: "for a database Qatlas Host does not know by its image (it dumps PostgreSQL, MariaDB, MySQL, MongoDB and Redis by itself). " +
			"command runs the backup command while the stack runs and saves its output. It needs a command. " +
			"short stop stops the stack during each regular backup, copies its data and starts it again. The stack is down meanwhile",
		textDatabaseNone:           "none: files as they are",
		textDatabaseCommand:        "own command",
		textDatabaseStop:           "short stop",
		textProblemDatabaseCommand: "The own command way needs a backup command. Add one or choose another way.",
		textDumpWayDump:            "Saved consistently by a dump of its database (%s), made inside the container with its own credentials while the stack runs.",
		textDumpWayCommand:         "Saved consistently by the backup command of the stack, run on the host while the stack runs.",
		textDumpWayStop:            "Saved consistently by a short stop: the stack is stopped during each regular backup, its data copied, and then started again.",
		textDumpWayFiles:           "The regular backup saves its files as they are. That is fine for plain files, but not for a running database.",
		textDumpLastSaved:          "Last run %s: saved.",
		textDumpLastSkipped:        "Last run %s: skipped, its container was not running, so its files rest and are saved as they are.",
		textDumpLastFailed:         "Last run %s: failed (%s). The backup saved the files as they are.",
		textDumpLastNone:           "No run yet. The next regular backup makes the first.",
		textDumpDowntime:           "Down for %s.",
	}
}

func backupDatabaseGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldBackupDatabase: "Andere Datenbank",
		textHintBackupDatabase: "für eine Datenbank, die Qatlas Host nicht am Image erkennt (PostgreSQL, MariaDB, MySQL, MongoDB und Redis sichert es selbst per Dump). " +
			"Befehl führt den Backup-Befehl aus, während der Stack läuft, und sichert seine Ausgabe. Er braucht einen Befehl. " +
			"Kurzer Stopp hält den Stack bei jedem regelmäßigen Backup an, kopiert seine Daten und startet ihn wieder. Dazwischen steht er still",
		textDatabaseNone:           "keine: Dateien wie sie sind",
		textDatabaseCommand:        "eigener Befehl",
		textDatabaseStop:           "kurzer Stopp",
		textProblemDatabaseCommand: "Der eigene Befehl braucht einen Backup-Befehl. Trage einen ein oder wähle einen anderen Weg.",
		textDumpWayDump:            "Konsistent gesichert durch einen Dump seiner Datenbank (%s), im Container mit dessen eigenen Zugangsdaten erstellt, während der Stack läuft.",
		textDumpWayCommand:         "Konsistent gesichert durch den Backup-Befehl des Stacks, auf dem Host ausgeführt, während der Stack läuft.",
		textDumpWayStop:            "Konsistent gesichert durch einen kurzen Stopp: Der Stack wird bei jedem regelmäßigen Backup angehalten, seine Daten werden kopiert, dann startet er wieder.",
		textDumpWayFiles:           "Das regelmäßige Backup sichert seine Dateien, wie sie sind. Das reicht für einfache Dateien, nicht für eine laufende Datenbank.",
		textDumpLastSaved:          "Letzter Lauf %s: gesichert.",
		textDumpLastSkipped:        "Letzter Lauf %s: übersprungen, der Container lief nicht, seine Dateien ruhen und werden, wie sie sind, gesichert.",
		textDumpLastFailed:         "Letzter Lauf %s: gescheitert (%s). Das Backup hat die Dateien, wie sie sind, gesichert.",
		textDumpLastNone:           "Noch kein Lauf. Das nächste regelmäßige Backup macht den ersten.",
		textDumpDowntime:           "Stand %s still.",
	}
}
