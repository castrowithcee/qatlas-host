package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the changed system files on the Unusual activity page. The kinds, the subjects of a group and the reasons
// of a look are looked up by their prefix and the value the service reports.
const (
	textKeyFileCheck     kittui.TextID = "key.filecheck"
	textTitleFileCheck   kittui.TextID = "title.anofiles"
	textAskFileCheck     kittui.TextID = "ask.anofiles"
	textWhatFileCheck    kittui.TextID = "what.anofiles"
	textWhatAcceptFiles  kittui.TextID = "what.anoacceptfiles"
	textAnoAcceptedFiles kittui.TextID = "ano.files.accepted"
	textAnoFilesStarted  kittui.TextID = "ano.files.started"
	textAnoFilesWaiting  kittui.TextID = "ano.files.waiting"
	textAnoFilesRunning  kittui.TextID = "ano.files.running"
	textAnoFileKind      kittui.TextID = "ano.files.kind."
	textAnoFileSubject   kittui.TextID = "ano.files.subject."
	textAnoFileRow       kittui.TextID = "ano.files.row"
	textAnoFileCount     kittui.TextID = "ano.files.count"
	textAnoOneFile       kittui.TextID = "ano.files.one"
	textAnoFilesMore     kittui.TextID = "ano.files.more"
	textFilesUnreadable  kittui.TextID = "ano.files.unreadable"
	textFilesNever       kittui.TextID = "ano.files.never"
	textFilesNeverDo     kittui.TextID = "ano.files.never.do"
	textFilesStarted     kittui.TextID = "ano.files.since"
	textFilesComplete    kittui.TextID = "ano.files.complete"
	textFilesIncomplete  kittui.TextID = "ano.files.incomplete"
	textFilesFailed      kittui.TextID = "ano.files.failed"
	textFilesStale       kittui.TextID = "ano.files.stale"
	textFilesStaleDo     kittui.TextID = "ano.files.stale.do"
	textFilesReason      kittui.TextID = "ano.files.reason."
)

func anomalyFilesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFileCheck:                     "Check system files",
		textTitleFileCheck:                   "Check system files",
		textAskFileCheck:                     "Look for changed system files now?",
		textWhatFileCheck:                    "sudo asks for your password. It runs in the background, after other heavy tasks of the host, and changes no system file.",
		textWhatAcceptFiles:                  "sudo asks for your password. Exactly the content that was seen goes into the stored state. A later change is reported again.",
		textAnoAcceptedFiles:                 "Marked as known: %s",
		textAnoFilesStarted:                  "The check was started. It runs in the background and may take a while.",
		textAnoFilesWaiting:                  "The check was started already and waits for its turn.",
		textAnoFilesRunning:                  "A check is running already.",
		textAnoFileKind + "new":              "new system files",
		textAnoFileKind + "changed":          "changed system files",
		textAnoFileKind + "deleted":          "deleted system files",
		textAnoFileSubject + "new":           "%d new system files in %s",
		textAnoFileSubject + "changed":       "%d changed system files in %s",
		textAnoFileSubject + "deleted":       "%d deleted system files in %s",
		textAnoFileRow:                       "  file",
		textAnoFileCount:                     "(%d files)",
		textAnoOneFile:                       "(1 file)",
		textAnoFilesMore:                     "and %d more files",
		textFilesUnreadable:                  "The last check of the system files cannot be read.",
		textFilesNever:                       "The system files are not checked yet.",
		textFilesNeverDo:                     "A check runs once a day.",
		textFilesStarted:                     "A check of the system files runs since %s.",
		textFilesComplete:                    "Last check of the system files: %s, complete, %s files compared, %s changes explained.",
		textFilesIncomplete:                  "The last check of the system files is incomplete.",
		textFilesFailed:                      "The last check of the system files failed.",
		textFilesStale:                       "The check of the system files is old.",
		textFilesStaleDo:                     "That is %d hours ago, so the daily check seems to be missing.",
		textFilesReason + "unread":           "some files could not be read",
		textFilesReason + "too-many":         "too many files changed to list them all",
		textFilesReason + "aide":             "AIDE is missing or could not run",
		textFilesReason + "stored-state":     "the stored state is damaged or cannot be written",
		textFilesReason + "package-database": "the package database cannot be read",
		textFilesReason + "host-changing":    "the host was being changed all the time",
		textFilesReason + "time-limit":       "it took too long",
		textFilesReason + "stopped":          "it was stopped or the host restarted",
	}
}

func anomalyFilesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFileCheck:                     "Systemdateien prüfen",
		textTitleFileCheck:                   "Systemdateien prüfen",
		textAskFileCheck:                     "Jetzt nach geänderten Systemdateien sehen?",
		textWhatFileCheck:                    "sudo fragt nach deinem Passwort. Die Prüfung läuft im Hintergrund, nach anderen aufwendigen Aufgaben des Hosts, und ändert keine Systemdatei.",
		textWhatAcceptFiles:                  "sudo fragt nach deinem Passwort. Genau der gesehene Inhalt kommt in den gespeicherten Stand. Eine spätere Änderung wird wieder gemeldet.",
		textAnoAcceptedFiles:                 "Als bekannt markiert: %s",
		textAnoFilesStarted:                  "Die Prüfung wurde gestartet. Sie läuft im Hintergrund und kann eine Weile dauern.",
		textAnoFilesWaiting:                  "Die Prüfung wurde schon gestartet und wartet, bis sie an der Reihe ist.",
		textAnoFilesRunning:                  "Eine Prüfung läuft bereits.",
		textAnoFileKind + "new":              "neue Systemdateien",
		textAnoFileKind + "changed":          "geänderte Systemdateien",
		textAnoFileKind + "deleted":          "gelöschte Systemdateien",
		textAnoFileSubject + "new":           "%d neue Systemdateien in %s",
		textAnoFileSubject + "changed":       "%d geänderte Systemdateien in %s",
		textAnoFileSubject + "deleted":       "%d gelöschte Systemdateien in %s",
		textAnoFileRow:                       "  Datei",
		textAnoFileCount:                     "(%d Dateien)",
		textAnoOneFile:                       "(1 Datei)",
		textAnoFilesMore:                     "und %d weitere Dateien",
		textFilesUnreadable:                  "Die letzte Prüfung der Systemdateien lässt sich nicht lesen.",
		textFilesNever:                       "Die Systemdateien sind noch nicht geprüft.",
		textFilesNeverDo:                     "Eine Prüfung läuft einmal am Tag.",
		textFilesStarted:                     "Eine Prüfung der Systemdateien läuft seit %s.",
		textFilesComplete:                    "Letzte Prüfung der Systemdateien: %s, vollständig, %s Dateien verglichen, %s Änderungen erklärt.",
		textFilesIncomplete:                  "Die letzte Prüfung der Systemdateien ist unvollständig.",
		textFilesFailed:                      "Die letzte Prüfung der Systemdateien ist gescheitert.",
		textFilesStale:                       "Die Prüfung der Systemdateien ist alt.",
		textFilesStaleDo:                     "Das ist %d Stunden her, die tägliche Prüfung scheint zu fehlen.",
		textFilesReason + "unread":           "einige Dateien ließen sich nicht lesen",
		textFilesReason + "too-many":         "zu viele Dateien sind geändert, um alle aufzulisten",
		textFilesReason + "aide":             "AIDE fehlt oder ließ sich nicht ausführen",
		textFilesReason + "stored-state":     "der gespeicherte Stand ist beschädigt oder kann nicht geschrieben werden",
		textFilesReason + "package-database": "die Paketdatenbank ist nicht lesbar",
		textFilesReason + "host-changing":    "der Host wurde ständig verändert",
		textFilesReason + "time-limit":       "sie hat zu lange gedauert",
		textFilesReason + "stopped":          "sie wurde abgebrochen oder der Host neu gestartet",
	}
}
