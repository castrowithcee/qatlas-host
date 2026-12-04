package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the conflict in the view Changes. A path is named, never the content of a file.
const (
	textKeyAbort               kittui.TextID = "key.abortconflict"
	textChangeConflict         kittui.TextID = "stackchanges.conflict"
	textConflictOpen           kittui.TextID = "stackchanges.conflictopen"
	textOpMerge                kittui.TextID = "stackchanges.opmerge"
	textOpCherryPick           kittui.TextID = "stackchanges.opcherrypick"
	textOpRevert               kittui.TextID = "stackchanges.oprevert"
	textOpRebase               kittui.TextID = "stackchanges.oprebase"
	textOpAm                   kittui.TextID = "stackchanges.opam"
	textOpConflict             kittui.TextID = "stackchanges.opconflict"
	textTitleAbort             kittui.TextID = "title.abortconflict"
	textAskAbort               kittui.TextID = "ask.abortconflict"
	textWhatAbort              kittui.TextID = "what.abortconflict"
	textDoneAborted            kittui.TextID = "done.abortconflict"
	textRefusedNoConflict      kittui.TextID = "stackchanges.refusednoconflict"
	textRefusedConflictChanged kittui.TextID = "stackchanges.refusedconflictchanged"
	textRefusedAbortRun        kittui.TextID = "stackchanges.refusedabortrun"
	textTitleConflictOpen      kittui.TextID = "title.conflictopen"
	textRefusedConflict        kittui.TextID = "stackchanges.refusedconflict"
)

func stackChangesAbortEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyAbort:       "abort conflict",
		textChangeConflict: "conflict",
		textConflictOpen: "%s. The paths marked ! are not merged. Commit and discard are refused until it is aborted: %s aborts it " +
			"and takes the folder back to before it.",
		textOpMerge:      "Merge open",
		textOpCherryPick: "Cherry-pick open",
		textOpRevert:     "Revert open",
		textOpRebase:     "Rebase open",
		textOpAm:         "Mailbox apply open",
		textOpConflict:   "Conflict open",
		textTitleAbort:   "Abort conflict",
		textAskAbort:     "Abort the conflict in %s?",
		textWhatAbort: "The folder goes back to its state before the operation. Any resolution made by hand in these paths is lost " +
			"and cannot be brought back. Files that are not versioned are not touched.",
		textDoneAborted:       "Aborted the conflict in %s.",
		textRefusedNoConflict: "Nothing was changed: the folder has no conflict any more. The list is read again.",
		textRefusedConflictChanged: "Nothing was changed: the conflict of the folder is not the one that was shown. The list is read " +
			"again: check it and abort again.",
		textRefusedAbortRun:   "Nothing was changed: a run of a stack of the folder is under way. Abort again when it has ended.",
		textTitleConflictOpen: "Conflict open",
		textRefusedConflict: "Nothing was changed: the folder has an unresolved conflict. Abort it with %s (abort conflict) or with " +
			"qhost source abort on the command line, then try again.",
	}
}

func stackChangesAbortGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyAbort:       "Konflikt abbrechen",
		textChangeConflict: "Konflikt",
		textConflictOpen: "%s. Die mit ! markierten Pfade sind nicht gemergt. Committen und Verwerfen sind bis zum Abbruch abgelehnt: " +
			"%s bricht ihn ab und setzt den Ordner auf den Stand davor zurück.",
		textOpMerge:      "Merge offen",
		textOpCherryPick: "Cherry-pick offen",
		textOpRevert:     "Revert offen",
		textOpRebase:     "Rebase offen",
		textOpAm:         "Mailbox-Anwendung offen",
		textOpConflict:   "Konflikt offen",
		textTitleAbort:   "Konflikt abbrechen",
		textAskAbort:     "Den Konflikt in %s abbrechen?",
		textWhatAbort: "Der Ordner geht auf den Stand vor der Operation zurück. Lösungen, die du in diesen Pfaden von Hand gemacht hast, " +
			"sind verloren und lassen sich nicht zurückholen. Dateien, die nicht versioniert sind, bleiben unberührt.",
		textDoneAborted:       "Konflikt in %s abgebrochen.",
		textRefusedNoConflict: "Nichts wurde geändert: Der Ordner hat keinen Konflikt mehr. Die Liste wird neu gelesen.",
		textRefusedConflictChanged: "Nichts wurde geändert: Der Konflikt des Ordners ist nicht der, der gezeigt wurde. Die Liste " +
			"wird neu gelesen: Prüfe sie und brich erneut ab.",
		textRefusedAbortRun:   "Nichts wurde geändert: Ein Lauf eines Stacks des Ordners ist im Gang. Brich erneut ab, wenn er beendet ist.",
		textTitleConflictOpen: "Konflikt offen",
		textRefusedConflict: "Nichts wurde geändert: Der Ordner hat einen ungelösten Konflikt. Brich ihn mit %s (Konflikt abbrechen) oder " +
			"mit qhost source abort auf der Kommandozeile ab und versuche es dann erneut.",
	}
}
