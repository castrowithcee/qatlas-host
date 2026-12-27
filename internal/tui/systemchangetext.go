package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The texts of Host > Changes and Host > Log. The sentences and commands of the journal and the action words of
// the action log are what the root command and the host service report; they come in as arguments in English.
const (
	textPageChanges kittui.TextID = "system.page.changes"
	textPageLog     kittui.TextID = "system.page.log"

	textColTime   kittui.TextID = "col.time"
	textColBy     kittui.TextID = "col.by"
	textColUndo   kittui.TextID = "col.undo"
	textColUser   kittui.TextID = "col.user"
	textColAction kittui.TextID = "col.action"

	textJournalReading kittui.TextID = "journal.reading"
	textJournalEmpty   kittui.TextID = "journal.empty"
	textJrnApplied     kittui.TextID = "journal.applied"
	textJrnFailed      kittui.TextID = "journal.failed"
	textJrnRestored    kittui.TextID = "journal.restored"
	textJrnUndone      kittui.TextID = "journal.undone"
	textJrnNotRestored kittui.TextID = "journal.notrestored"
	textUndoPossible   kittui.TextID = "journal.undopossible"
	textJrnAutomatic   kittui.TextID = "journal.automatic"
	textJournalUndo    kittui.TextID = "journal.undo"
	textNoUndoUndone   kittui.TextID = "journal.noundo.undone"
	textNoUndoFailed   kittui.TextID = "journal.noundo.failed"
	textNoUndoFinal    kittui.TextID = "journal.noundo.final"
	textNoUndoTitle    kittui.TextID = "journal.noundo.title"
	textKeyUndo        kittui.TextID = "key.undo"
	textAskUndo        kittui.TextID = "ask.undo"
	textUndoNote       kittui.TextID = "host.undonote"
	textUndoDone       kittui.TextID = "host.undodone"

	textHostNotRestored  kittui.TextID = "host.notrestored"
	textNotRestoredAgain kittui.TextID = "host.notrestored.again"
	textNotRestoredEnded kittui.TextID = "host.notrestored.ended"

	textLogReading      kittui.TextID = "hostlog.reading"
	textLogEmpty        kittui.TextID = "hostlog.empty"
	textLogNotRunning                 = tuiparts.TextServiceDown
	textLogNoAccess                   = tuiparts.TextServiceNoAccess
	textLogSuccess      kittui.TextID = "hostlog.success"
	textLogFailure      kittui.TextID = "hostlog.failure"
	textLogFailureCode  kittui.TextID = "hostlog.failurecode"
	textLogUndoOf       kittui.TextID = "hostlog.undoof"
	textChainChecking   kittui.TextID = "chain.checking"
	textChainNone       kittui.TextID = "chain.none"
	textChainIntact     kittui.TextID = "chain.intact"
	textChainDamaged    kittui.TextID = "chain.damaged"
	textChainBroken     kittui.TextID = "chain.broken"
	textChainMore       kittui.TextID = "chain.more"
	textChainUnparsable kittui.TextID = "chain.unparsable"
	textChainGenesis    kittui.TextID = "chain.genesis"
	textChainMissing    kittui.TextID = "chain.missing"
	textChainLink       kittui.TextID = "chain.link"
)

func changesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageChanges: "Changes",
		textPageLog:     "Log",

		textColTime:   "time",
		textColBy:     "by",
		textColUndo:   "undo",
		textColUser:   "user",
		textColAction: "action",

		textJournalReading: "Reading the journal...",
		textJournalEmpty:   "The journal holds no change yet.",
		textJrnApplied:     "done",
		textJrnFailed:      "failed",
		textJrnRestored:    "restored",
		textJrnUndone:      "undone",
		textJrnNotRestored: "failed, not reverted",
		textUndoPossible:   "possible",
		textJrnAutomatic:   "Qatlas Host itself",
		textJournalUndo:    "Undo: %s",
		textNoUndoUndone:   "This change was undone already.",
		textNoUndoFailed:   "This change did not stand, so there is nothing to undo.",
		textNoUndoFinal:    "This change cannot be undone, as a deleted home or an undo itself.",
		textNoUndoTitle:    "Not undone: %s",
		textKeyUndo:        "undo",
		textAskUndo:        "Undo the change: %s",
		textUndoNote:       "Runs with sudo and goes into the journal. The undo itself cannot be undone.",
		textUndoDone:       "Journal entry %s. An undo is not undone.",

		textHostNotRestored:  "Failed, the change is not reverted: %s",
		textNotRestoredAgain: "The change is not reverted. It is tried once more at %s. To revert it now, run sudo qhost host undo %s.",
		textNotRestoredEnded: "The change is not reverted and no further attempt follows. Run sudo qhost host undo %s.",

		textLogReading: "Reading the action log...",
		textLogEmpty:   "The action log holds no entry yet.",

		textLogSuccess:      "success",
		textLogFailure:      "failure",
		textLogFailureCode:  "failure: %s",
		textLogUndoOf:       "%s, undo of %s",
		textChainChecking:   "Checking the chain of hashes...",
		textChainNone:       "Chain of hashes: no day to check yet.",
		textChainIntact:     "Chain of hashes intact: %d days with %d entries checked.",
		textChainDamaged:    "%d unreadable lines are documented and leave it intact.",
		textChainBroken:     "Chain of hashes broken on %s, line %d: %s.",
		textChainMore:       "Further days are broken too.",
		textChainUnparsable: "the line is no log entry",
		textChainGenesis:    "the first entry does not start the chain",
		textChainMissing:    "entries are missing without a retention cut",
		textChainLink:       "the entry does not follow from the one before",
	}
}

func changesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageChanges: "Änderungen",
		textPageLog:     "Protokoll",

		textColTime:   "Zeit",
		textColBy:     "von",
		textColUndo:   "Rückgängig",
		textColUser:   "Benutzer",
		textColAction: "Aktion",

		textJournalReading: "Das Journal wird gelesen...",
		textJournalEmpty:   "Das Journal enthält noch keine Änderung.",
		textJrnApplied:     "erledigt",
		textJrnFailed:      "fehlgeschlagen",
		textJrnRestored:    "zurückgesetzt",
		textJrnUndone:      "rückgängig gemacht",
		textJrnNotRestored: "fehlgeschlagen, nicht zurückgenommen",
		textUndoPossible:   "möglich",
		textJrnAutomatic:   "Qatlas Host selbst",
		textJournalUndo:    "Rückgängig: %s",
		textNoUndoUndone:   "Diese Änderung wurde schon rückgängig gemacht.",
		textNoUndoFailed:   "Diese Änderung ist nicht wirksam geworden, es gibt nichts rückgängig zu machen.",
		textNoUndoFinal:    "Diese Änderung lässt sich nicht rückgängig machen, etwa ein gelöschtes Home oder ein Rückgängigmachen selbst.",
		textNoUndoTitle:    "Nicht rückgängig gemacht: %s",
		textKeyUndo:        "rückgängig",
		textAskUndo:        "Änderung rückgängig machen: %s",
		textUndoNote:       "Läuft mit sudo und steht im Journal. Das Rückgängigmachen selbst lässt sich nicht rückgängig machen.",
		textUndoDone:       "Journaleintrag %s. Ein Rückgängigmachen wird nicht rückgängig gemacht.",

		textHostNotRestored:  "Fehlgeschlagen, die Änderung ist nicht zurückgenommen: %s",
		textNotRestoredAgain: "Die Änderung ist nicht zurückgenommen. Um %s wird es einmal erneut versucht. Sofort zurücknehmen: sudo qhost host undo %s.",
		textNotRestoredEnded: "Die Änderung ist nicht zurückgenommen, und es folgt kein weiterer Versuch. Führe sudo qhost host undo %s aus.",

		textLogReading: "Das Aktionsprotokoll wird gelesen...",
		textLogEmpty:   "Das Aktionsprotokoll enthält noch keinen Eintrag.",

		textLogSuccess:      "Erfolg",
		textLogFailure:      "Fehler",
		textLogFailureCode:  "Fehler: %s",
		textLogUndoOf:       "%s, Rückgängig von %s",
		textChainChecking:   "Die Kette der Hashes wird geprüft...",
		textChainNone:       "Kette der Hashes: noch kein Tag zu prüfen.",
		textChainIntact:     "Kette der Hashes intakt: %d Tage mit %d Einträgen geprüft.",
		textChainDamaged:    "%d unlesbare Zeilen sind dokumentiert und lassen sie intakt.",
		textChainBroken:     "Kette der Hashes gebrochen am %s, Zeile %d: %s.",
		textChainMore:       "Weitere Tage sind ebenfalls gebrochen.",
		textChainUnparsable: "Die Zeile ist kein Protokolleintrag",
		textChainGenesis:    "Der erste Eintrag beginnt die Kette nicht",
		textChainMissing:    "Einträge fehlen ohne dokumentierten Schnitt der Aufbewahrung",
		textChainLink:       "Der Eintrag folgt nicht aus dem davor",
	}
}
