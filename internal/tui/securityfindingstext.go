package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the open suspicions and findings and of the comparison of the program files on the Unusual activity
// page. The finding kinds and the reasons of a comparison are looked up by their prefix and the value the service reports.
const (
	textKeyClear           kittui.TextID = "key.anoclear"
	textKeyProgramCheck    kittui.TextID = "key.programcheck"
	textTitleClear         kittui.TextID = "title.anoclear"
	textTitleAccept        kittui.TextID = "title.anoaccept"
	textTitleProgramCheck  kittui.TextID = "title.anocheck"
	textAskClear           kittui.TextID = "ask.anoclear"
	textWhatClear          kittui.TextID = "what.anoclear"
	textLeadClear          kittui.TextID = "lead.anoclear"
	textFieldClearReason   kittui.TextID = "field.anoreason"
	textHintClearReason    kittui.TextID = "hint.anoreason"
	textProblemReasonEmpty kittui.TextID = "problem.anoreason.empty"
	textProblemReasonLong  kittui.TextID = "problem.anoreason.long"
	textProblemReasonChars kittui.TextID = "problem.anoreason.chars"
	textAskAccept          kittui.TextID = "ask.anoaccept"
	textWhatAccept         kittui.TextID = "what.anoaccept"
	textAskProgramCheck    kittui.TextID = "ask.anocheck"
	textWhatProgramCheck   kittui.TextID = "what.anocheck"
	textAnoCleared         kittui.TextID = "ano.cleared"
	textAnoAccepted        kittui.TextID = "ano.accepted"
	textAnoCheckStarted    kittui.TextID = "ano.check.started"
	textAnoCheckWaiting    kittui.TextID = "ano.check.waiting"
	textAnoCheckRunning    kittui.TextID = "ano.check.running"
	textAnoSuspicion       kittui.TextID = "ano.suspicion"
	textAnoAfterFailures   kittui.TextID = "ano.afterfailures"
	textAnoBannedBy        kittui.TextID = "ano.bannedby"
	textAnoProgram         kittui.TextID = "ano.program"
	textAnoGone            kittui.TextID = "ano.gone"
	textAnoSame            kittui.TextID = "ano.same"
	textAnoPackage         kittui.TextID = "ano.package"
	textAnoNoPackage       kittui.TextID = "ano.nopackage"
	textAnoFinding         kittui.TextID = "ano.finding."
	textCheckUnreadable    kittui.TextID = "ano.check.unreadable"
	textCheckNever         kittui.TextID = "ano.check.never"
	textCheckStarted       kittui.TextID = "ano.check.since"
	textCheckComplete      kittui.TextID = "ano.check.complete"
	textCheckIncomplete    kittui.TextID = "ano.check.incomplete"
	textCheckFailed        kittui.TextID = "ano.check.failed"
	textCheckStale         kittui.TextID = "ano.check.stale"
	textCheckReason        kittui.TextID = "ano.check.reason."
)

func securityFindingsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyClear:                    "Clear suspicion",
		textKeyProgramCheck:             "Compare programs",
		textTitleClear:                  "Clear suspicion",
		textTitleAccept:                 "Mark finding as known",
		textTitleProgramCheck:           "Compare program files",
		textAskClear:                    "Clear the suspicion of a break-in of %s from %s?",
		textWhatClear:                   "sudo asks for your password. The suspicion leaves the list, and your reason is recorded.",
		textLeadClear:                   "Clear it only when you know the login was harmless. Say why.",
		textFieldClearReason:            "Reason",
		textHintClearReason:             "one line, such as: that was me from the office",
		textProblemReasonEmpty:          "Give a reason.",
		textProblemReasonLong:           "The reason may have at most %d characters.",
		textProblemReasonChars:          "The reason may not hold control characters.",
		textAskAccept:                   "Mark %s as known?",
		textWhatAccept:                  "sudo asks for your password. The finding leaves the list. A later change of the file is a new finding.",
		textAskProgramCheck:             "Compare the program files with their packages now?",
		textWhatProgramCheck:            "sudo asks for your password. It runs in the background, after other heavy tasks of the host, and changes nothing.",
		textAnoCleared:                  "The suspicion of %s from %s is cleared.",
		textAnoAccepted:                 "%s is known now.",
		textAnoCheckStarted:             "The comparison was started. It runs in the background and may take a while.",
		textAnoCheckWaiting:             "The comparison was started already and waits for its turn.",
		textAnoCheckRunning:             "A comparison is running already.",
		textAnoSuspicion:                "BREAK-IN SUSPECTED",
		textAnoAfterFailures:            "%d failed logins before",
		textAnoBannedBy:                 "banned by %s",
		textAnoProgram:                  "program changed",
		textAnoGone:                     "(no longer there)",
		textAnoSame:                     "(differs no longer)",
		textAnoPackage:                  "(package %s)",
		textAnoNoPackage:                "(package no longer installed)",
		textAnoFinding + "unit":         "new service or timer",
		textAnoFinding + "cron":         "new cron job",
		textAnoFinding + "root-account": "new account with root rights",
		textAnoFinding + "preload":      "new preloaded library",
		textCheckUnreadable:             "The result of the last comparison of the program files cannot be read. See the log of the host service.",
		textCheckNever:                  "The program files were not compared yet.",
		textCheckStarted:                "A comparison of the program files runs since %s.",
		textCheckComplete:               "Last comparison of the program files: %s, complete, %d programs compared.",
		textCheckIncomplete:             "Last comparison of the program files: %s, incomplete: %s.",
		textCheckFailed:                 "Last comparison of the program files: %s, failed: %s.",
		textCheckStale:                  "That is %d hours ago, so the daily comparison seems to be missing.",
		textCheckReason + "unread":      "some programs could not be read",
		textCheckReason + "too-many":    "too many programs differ to list them all",
		textCheckReason + "package-manager-warning": "the package manager warned and may have left out packages",
		textCheckReason + "package-database":        "the package database is damaged or cannot compare",
		textCheckReason + "unsupported":             "this system has no package manager that qhost knows",
		textCheckReason + "packages-changing":       "packages were being installed all the time",
		textCheckReason + "time-limit":              "it took too long",
		textCheckReason + "stopped":                 "it was stopped or the host restarted",
	}
}

func securityFindingsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyClear:                    "Verdacht klären",
		textKeyProgramCheck:             "Programme vergleichen",
		textTitleClear:                  "Verdacht klären",
		textTitleAccept:                 "Fund als bekannt markieren",
		textTitleProgramCheck:           "Programmdateien vergleichen",
		textAskClear:                    "Den Verdacht auf Einbruch von %s über %s als geklärt markieren?",
		textWhatClear:                   "sudo fragt nach deinem Passwort. Der Verdacht verschwindet aus der Liste, und dein Grund wird festgehalten.",
		textLeadClear:                   "Kläre ihn nur, wenn du weißt, dass die Anmeldung harmlos war. Nenne den Grund.",
		textFieldClearReason:            "Grund",
		textHintClearReason:             "eine Zeile, etwa: das war ich aus dem Büro",
		textProblemReasonEmpty:          "Nenne einen Grund.",
		textProblemReasonLong:           "Der Grund darf höchstens %d Zeichen haben.",
		textProblemReasonChars:          "Der Grund darf keine Steuerzeichen enthalten.",
		textAskAccept:                   "%s als bekannt markieren?",
		textWhatAccept:                  "sudo fragt nach deinem Passwort. Der Fund verschwindet aus der Liste. Eine spätere Änderung der Datei ist ein neuer Fund.",
		textAskProgramCheck:             "Die Programmdateien jetzt mit ihren Paketen vergleichen?",
		textWhatProgramCheck:            "sudo fragt nach deinem Passwort. Der Vergleich läuft im Hintergrund, nach anderen aufwendigen Aufgaben des Hosts, und ändert nichts.",
		textAnoCleared:                  "Der Verdacht zu %s von %s ist geklärt.",
		textAnoAccepted:                 "%s ist jetzt bekannt.",
		textAnoCheckStarted:             "Der Vergleich wurde gestartet. Er läuft im Hintergrund und kann eine Weile dauern.",
		textAnoCheckWaiting:             "Der Vergleich wurde schon gestartet und wartet, bis er an der Reihe ist.",
		textAnoCheckRunning:             "Ein Vergleich läuft bereits.",
		textAnoSuspicion:                "EINBRUCHSVERDACHT",
		textAnoAfterFailures:            "vorher %d fehlgeschlagene Anmeldungen",
		textAnoBannedBy:                 "gesperrt durch %s",
		textAnoProgram:                  "Programm verändert",
		textAnoGone:                     "(nicht mehr vorhanden)",
		textAnoSame:                     "(weicht nicht mehr ab)",
		textAnoPackage:                  "(Paket %s)",
		textAnoNoPackage:                "(Paket nicht mehr installiert)",
		textAnoFinding + "unit":         "neuer Dienst oder Timer",
		textAnoFinding + "cron":         "neuer Cronjob",
		textAnoFinding + "root-account": "neues Konto mit Root-Rechten",
		textAnoFinding + "preload":      "neue vorgeladene Bibliothek",
		textCheckUnreadable:             "Das Ergebnis des letzten Vergleichs der Programmdateien ist nicht lesbar. Sieh ins Protokoll des Host-Dienstes.",
		textCheckNever:                  "Die Programmdateien wurden noch nicht verglichen.",
		textCheckStarted:                "Ein Vergleich der Programmdateien läuft seit %s.",
		textCheckComplete:               "Letzter Vergleich der Programmdateien: %s, vollständig, %d Programme verglichen.",
		textCheckIncomplete:             "Letzter Vergleich der Programmdateien: %s, unvollständig: %s.",
		textCheckFailed:                 "Letzter Vergleich der Programmdateien: %s, fehlgeschlagen: %s.",
		textCheckStale:                  "Das ist %d Stunden her, der tägliche Vergleich scheint zu fehlen.",
		textCheckReason + "unread":      "einige Programme ließen sich nicht lesen",
		textCheckReason + "too-many":    "zu viele Programme weichen ab, um alle aufzulisten",
		textCheckReason + "package-manager-warning": "die Paketverwaltung hat gewarnt und womöglich Pakete ausgelassen",
		textCheckReason + "package-database":        "die Paketdatenbank ist beschädigt oder kann nicht vergleichen",
		textCheckReason + "unsupported":             "dieses System hat keine Paketverwaltung, die qhost kennt",
		textCheckReason + "packages-changing":       "es wurden ständig Pakete installiert",
		textCheckReason + "time-limit":              "er hat zu lange gedauert",
		textCheckReason + "stopped":                 "er wurde abgebrochen oder der Host neu gestartet",
	}
}
