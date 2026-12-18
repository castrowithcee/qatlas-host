package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the regular backup page of the Backups area.
const (
	textPageBkTargets    kittui.TextID = "page.bktargets"
	textPageBkRegular    kittui.TextID = "page.bkregular"
	textBkrTitle         kittui.TextID = "bkr.title"
	textBkrOn            kittui.TextID = "bkr.on"
	textBkrOff           kittui.TextID = "bkr.off"
	textBkrUnreadState   kittui.TextID = "bkr.unreadstate"
	textBkrReadingState  kittui.TextID = "bkr.readingstate"
	textBkrReading       kittui.TextID = "bkr.reading"
	textBkrUnread        kittui.TextID = "bkr.unread"
	textBkrTarget        kittui.TextID = "bkr.target"
	textBkrNoTarget      kittui.TextID = "bkr.notarget"
	textBkrTime          kittui.TextID = "bkr.time"
	textBkrNoPlace       kittui.TextID = "bkr.noplace"
	textBkrNoPlaceWarn   kittui.TextID = "bkr.noplacewarn"
	textBkrLastNone      kittui.TextID = "bkr.lastnone"
	textBkrLastOK        kittui.TextID = "bkr.lastok"
	textBkrLastFailed    kittui.TextID = "bkr.lastfailed"
	textBkrLastError     kittui.TextID = "bkr.lasterror"
	textBkrResultError   kittui.TextID = "bkr.resulterror"
	textBkrDumpsFailed   kittui.TextID = "bkr.dumpsfailed"
	textBkrCheckNone     kittui.TextID = "bkr.checknone"
	textBkrCheckOK       kittui.TextID = "bkr.checkok"
	textBkrCheckSkipped  kittui.TextID = "bkr.checkskipped"
	textBkrCheckFailed   kittui.TextID = "bkr.checkfailed"
	textBkrCheckError    kittui.TextID = "bkr.checkerror"
	textBkrCheckUnread   kittui.TextID = "bkr.checkunread"
	textBkrStepCheck     kittui.TextID = "bkr.stepcheck"
	textBkrStepSelect    kittui.TextID = "bkr.stepselect"
	textBkrStepRestore   kittui.TextID = "bkr.steprestore"
	textBkrNoticeMissing kittui.TextID = "bkr.noticemissing"
	textBkrNoticeFailed  kittui.TextID = "bkr.noticefailed"
	textBkrNoticeStale   kittui.TextID = "bkr.noticestale"
	textBkrSnapAt        kittui.TextID = "bkr.snapat"
	textBkrSnapError     kittui.TextID = "bkr.snaperror"
	textBkrSnapMore      kittui.TextID = "bkr.snapmore"
	textBkrSnapEmpty     kittui.TextID = "bkr.snapempty"
	textBkrSettings      kittui.TextID = "bkr.settings"
	textBkrScope         kittui.TextID = "bkr.scope"
	textBkrNotOn         kittui.TextID = "bkr.noton"
	textBkrNeedTarget    kittui.TextID = "bkr.needtarget"
	textColBkrSnapshot   kittui.TextID = "bkr.colsnapshot"
	textColBkrTime       kittui.TextID = "bkr.coltime"
	textColBkrSize       kittui.TextID = "bkr.colsize"
	textColBkrAdded      kittui.TextID = "bkr.coladded"
	textKeyBkOn          kittui.TextID = "key.bkon"
	textKeyBkOff         kittui.TextID = "key.bkoff"
	textKeyBkNow         kittui.TextID = "key.bknow"
	textTitleBkEnable    kittui.TextID = "title.bkenable"
	textLeadBkEnable     kittui.TextID = "bkr.leadenable"
	textFieldBkTarget    kittui.TextID = "bkr.fieldtarget"
	textHintBkTarget     kittui.TextID = "bkr.hinttarget"
	textAskBkEnable      kittui.TextID = "bkr.askenable"
	textWhatBkEnable     kittui.TextID = "bkr.whatenable"
	textAskBkOff         kittui.TextID = "bkr.askoff"
	textWhatBkOff        kittui.TextID = "bkr.whatoff"
	textAskBkNow         kittui.TextID = "bkr.asknow"
	textWhatBkNow        kittui.TextID = "bkr.whatnow"
)

// backupNoticeTexts say what the Overview warns about, by the notice of the host service.
var backupNoticeTexts = map[string]kittui.TextID{
	"missing": textBkrNoticeMissing, "failed": textBkrNoticeFailed, "stale": textBkrNoticeStale,
}

// backupCheckSteps name the steps of the weekly check, by the step of the result.
var backupCheckSteps = map[string]kittui.TextID{"check": textBkrStepCheck, "select": textBkrStepSelect, "restore": textBkrStepRestore}

var backupRegularTexts = map[kittui.TextID][2]string{
	textPageBkTargets: {"Targets", "Ziele"},
	textPageBkRegular: {"Regular backup", "Regelmäßiges Backup"},
	textBkrTitle:      {"Regular backup", "Regelmäßiges Backup"},
	textBkrOn:         {"switched on", "eingeschaltet"},
	textBkrOff:        {"switched off", "ausgeschaltet"},
	textBkrUnreadState: {
		"not read",
		"nicht gelesen",
	},
	textBkrReadingState: {"reading…", "wird gelesen…"},
	textBkrReading:      {"Reading the regular backup…", "Das regelmäßige Backup wird gelesen…"},
	textBkrUnread: {
		"The regular backup cannot be read from the host service: %s. Only root and the administrators in the group qhost may read it.",
		"Das regelmäßige Backup lässt sich nicht vom Host-Dienst lesen: %s. Nur root und die Administratoren der Gruppe qhost dürfen es lesen.",
	},
	textBkrTarget:   {"Target: %s", "Ziel: %s"},
	textBkrNoTarget: {"none chosen yet", "noch keines gewählt"},
	textBkrTime:     {"Time: %s (the backup place of the schedule)", "Zeit: %s (der Platz „Backup“ des Zeitplans)"},
	textBkrNoPlace:  {"unknown, the schedule cannot be read", "unbekannt, der Zeitplan lässt sich nicht lesen"},
	textBkrNoPlaceWarn: {
		"The time of the backup is not known: %s. Check the schedule first.",
		"Die Zeit des Backups ist nicht bekannt: %s. Prüfe zuerst den Zeitplan.",
	},
	textBkrLastNone: {"Last run: none yet", "Letzter Lauf: noch keiner"},
	textBkrLastOK: {
		"Last run: ended well at %s, took %s, read %s, %s of it new data",
		"Letzter Lauf: gut beendet um %s, Dauer %s, gelesen %s, davon neue Daten %s",
	},
	textBkrLastFailed: {
		"Last run: failed at %s after %s in the step %s",
		"Letzter Lauf: fehlgeschlagen um %s nach %s im Schritt %s",
	},
	textBkrLastError: {"Error: %s", "Fehler: %s"},
	textBkrDumpsFailed: {
		"No dump of: %s. The backup saved the files of these databases as they are, which may not restore cleanly.",
		"Kein Dump von: %s. Das Backup hat die Dateien dieser Datenbanken gesichert, wie sie sind; sie lassen sich womöglich nicht sauber wiederherstellen.",
	},
	textBkrResultError: {
		"The result of the last run cannot be read: %s",
		"Das Ergebnis des letzten Laufs lässt sich nicht lesen: %s",
	},
	textBkrCheckNone: {
		"Weekly check: none yet. Once a week the system reads a share of the backup data and restores a few random files to prove that the backups can be restored.",
		"Wöchentliche Prüfung: noch keine. Einmal in der Woche liest das System einen Teil der Backup-Daten und stellt einige zufällige Dateien wieder her, um zu belegen, dass sich die Backups wiederherstellen lassen.",
	},
	textBkrCheckOK: {
		"Weekly check: ended well at %s, took %s. It read %d%% of the data and restored %d of %d random files intact.",
		"Wöchentliche Prüfung: gut beendet um %s, Dauer %s. Sie las %d%% der Daten und stellte %d von %d zufälligen Dateien unversehrt wieder her.",
	},
	textBkrCheckSkipped: {
		"Weekly check: ended well at %s, took %s. It read %d%% of the data. There was no snapshot yet to restore files from.",
		"Wöchentliche Prüfung: gut beendet um %s, Dauer %s. Sie las %d%% der Daten. Es gab noch keinen Stand, aus dem sich Dateien wiederherstellen ließen.",
	},
	textBkrCheckFailed: {
		"Weekly check: FAILED at %s after %s in the step %s. It was set to read %d%% of the data; %d of %d chosen files were restored intact. The backups may not be restorable, look at the repository soon.",
		"Wöchentliche Prüfung: FEHLGESCHLAGEN um %s nach %s im Schritt %s. Sie sollte %d%% der Daten lesen, %d von %d gewählten Dateien wurden unversehrt wiederhergestellt. Die Backups lassen sich womöglich nicht wiederherstellen, sieh bald im Repository nach.",
	},
	textBkrCheckError:  {"Check error: %s", "Fehler der Prüfung: %s"},
	textBkrCheckUnread: {"The result of the weekly check cannot be read: %s", "Das Ergebnis der wöchentlichen Prüfung lässt sich nicht lesen: %s"},
	textBkrStepCheck:   {"reading the data (check)", "Daten lesen (check)"},
	textBkrStepSelect:  {"choosing the files (select)", "Dateien wählen (select)"},
	textBkrStepRestore: {"restoring the files (restore)", "Dateien wiederherstellen (restore)"},
	textBkrNoticeMissing: {
		"No result of a run yet. The Overview warns until the first run has ended; start one with the key below.",
		"Noch kein Ergebnis eines Laufs. Die Übersicht warnt, bis der erste Lauf beendet ist. Starte einen mit der Taste unten.",
	},
	textBkrNoticeFailed: {
		"The last run did not end well, so the newest data may not be saved. The Overview warns until a run ends well.",
		"Der letzte Lauf endete nicht gut, die neuesten Daten sind womöglich nicht gesichert. Die Übersicht warnt, bis ein Lauf gut endet.",
	},
	textBkrNoticeStale: {
		"The last good run is older than the schedule allows. Check the timer and the target. The Overview warns until a run ends well.",
		"Der letzte gute Lauf ist älter, als der Zeitplan erlaubt. Prüfe Timer und Ziel. Die Übersicht warnt, bis ein Lauf gut endet.",
	},
	textBkrSnapAt: {
		"Snapshots as the last run saw them, at %s",
		"Stände, wie der letzte Lauf sie sah, um %s",
	},
	textBkrSnapError: {
		"The list was not refreshed by the last run: %s",
		"Der letzte Lauf hat die Liste nicht erneuert: %s",
	},
	textBkrSnapMore: {"%d older snapshots are not shown.", "%d ältere Stände werden nicht gezeigt."},
	textBkrSnapEmpty: {
		"No snapshot listed yet. The list fills after a run.",
		"Noch kein Stand gelistet. Die Liste füllt sich nach einem Lauf.",
	},
	textBkrSettings: {
		"Scope, exceptions and retention (7 daily, 4 weekly and 12 monthly snapshots at first) change with: sudo qhost backup settings --help.",
		"Umfang, Ausnahmen und Aufbewahrung (zunächst 7 tägliche, 4 wöchentliche und 12 monatliche Stände) ändern sich mit: sudo qhost backup settings --help.",
	},
	textBkrScope: {
		"Every backup saves: %s. It also saves a description of the host (host.json: system, hardware, software, accounts, network and the setup of qhost, never a secret) and the list of installed packages. Of /usr/local it leaves out the files of qhost.",
		"Jedes Backup sichert: %s. Dazu kommen eine Beschreibung des Hosts (host.json: System, Hardware, Software, Konten, Netz und Einrichtung von qhost, nie ein Geheimnis) und die Liste der installierten Pakete. Von /usr/local fehlen die Dateien von qhost.",
	},
	textBkrNotOn: {
		"The regular backup is not switched on.",
		"Das regelmäßige Backup ist nicht eingeschaltet.",
	},
	textBkrNeedTarget: {
		"Set up a backup target on the Targets page first.",
		"Richte zuerst auf der Seite Ziele ein Backup-Ziel ein.",
	},
	textColBkrSnapshot: {"Snapshot", "Stand"},
	textColBkrTime:     {"Time", "Zeit"},
	textColBkrSize:     {"Size", "Größe"},
	textColBkrAdded:    {"New data", "Neue Daten"},
	textKeyBkOn:        {"switch on", "einschalten"},
	textKeyBkOff:       {"switch off", "ausschalten"},
	textKeyBkNow:       {"run now", "jetzt sichern"},
	textTitleBkEnable:  {"Switch on the regular backup", "Regelmäßiges Backup einschalten"},
	textLeadBkEnable: {
		"Choose the target the backups go to. They run at the time of the backup place of the schedule. Choosing another target later moves the backups there; the snapshots at the old target stay.",
		"Wähle das Ziel, an das die Backups gehen. Sie laufen zur Zeit des Platzes „Backup“ im Zeitplan. Ein anderes Ziel später verlegt die Backups dorthin, die Stände am alten Ziel bleiben.",
	},
	textFieldBkTarget: {"Target", "Ziel"},
	textHintBkTarget:  {"one of the targets of the Targets page", "eines der Ziele der Seite Ziele"},
	textAskBkEnable: {
		"Switch on the regular backup to the target %s (%s), at %s?",
		"Das regelmäßige Backup an das Ziel %s (%s) einschalten, zur Zeit %s?",
	},
	textWhatBkEnable: {
		"qhost writes a service and a timer of systemd. From then on the system runs the tool of the target (restic or borg) as root in a sandbox that reads everything, writes only its cache, its result and, for a folder on the host, the folder of the target, and reaches only the target; qhost does not run the backup itself. Before each backup two steps run qhost as root outside the sandbox: one asks every deploy service to dump the databases of its stacks while they run, inside each database container with the credentials from that container's own environment, and keeps the last dump of each in its state folder, which the backup saves, the other writes host.json, a description of the host without a secret. A stack set to a short stop is stopped for a moment to copy its data. A failed step does not stop the backup. Switch it off again with the key on this page.",
		"qhost schreibt einen Dienst und einen Timer von systemd. Danach führt das System das Werkzeug des Ziels (restic oder borg) als root in einer Sandbox aus, die alles liest, nur ihren Cache, ihr Ergebnis und bei einem Ordner auf dem Host den Ordner des Ziels schreibt und nur das Ziel erreicht. qhost führt das Backup nicht selbst aus. Vor jedem Backup führen zwei Schritte qhost aus, als root außerhalb der Sandbox: Einer lässt jeden Deploy-Dienst die Datenbanken seiner Stacks sichern, während sie laufen, im jeweiligen Datenbank-Container mit den Zugangsdaten aus dessen eigener Umgebung, und legt den letzten Dump je Datenbank im Zustandsordner des Dienstes ab, den das Backup sichert, der andere schreibt host.json, eine Beschreibung des Hosts ohne Geheimnis. Ein Stack mit kurzem Stopp wird für einen Moment angehalten, um seine Daten zu kopieren. Ein gescheiterter Schritt hält das Backup nicht auf. Mit der Taste dieser Seite schaltest du es wieder aus.",
	},
	textAskBkOff: {
		"Switch off the regular backup (target %s)?",
		"Das regelmäßige Backup (Ziel %s) ausschalten?",
	},
	textWhatBkOff: {
		"The timer and the service are removed. A backup that is running still ends. The target, its repository and its snapshots stay, and so do the settings; switch it on again at any time.",
		"Timer und Dienst werden entfernt. Ein laufendes Backup endet noch. Ziel, Repository und Stände bleiben, ebenso die Einstellungen. Du kannst es jederzeit wieder einschalten.",
	},
	textAskBkNow: {
		"Start a backup to the target %s now, out of the schedule?",
		"Jetzt ein Backup an das Ziel %s starten, außer der Reihe?",
	},
	textWhatBkNow: {
		"The system starts the backup unit in the background. It waits for its turn among the heavy tasks of the host, so it may begin later. It adds a snapshot and removes the snapshots beyond the retention. Its result shows on this page once it has ended; reload the page to read it again.",
		"Das System startet die Backup-Unit im Hintergrund. Sie wartet auf ihren Platz unter den schweren Aufgaben des Hosts und beginnt womöglich später. Sie legt einen Stand an und entfernt die Stände jenseits der Aufbewahrung. Das Ergebnis erscheint hier nach dem Ende, lade die Seite neu, um es zu lesen.",
	},
}

func backupRegularEnglish() map[kittui.TextID]string { return pickTexts(backupRegularTexts, 0) }

func backupRegularGerman() map[kittui.TextID]string { return pickTexts(backupRegularTexts, 1) }
