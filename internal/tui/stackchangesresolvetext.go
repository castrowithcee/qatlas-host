package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of settling an open merge in the view Changes. A path is named, never the content of a file.
const (
	textKeyTakeMine           kittui.TextID = "key.takemine"
	textKeyTakeTheirs         kittui.TextID = "key.taketheirs"
	textKeyEditConflict       kittui.TextID = "key.editconflict"
	textKeyCommitMerge        kittui.TextID = "key.commitmerge"
	textMergeOpen             kittui.TextID = "stackchanges.mergeopen"
	textMergeReady            kittui.TextID = "stackchanges.mergeready"
	textTitleResolve          kittui.TextID = "title.resolve"
	textAskResolveMine        kittui.TextID = "ask.resolvemine"
	textAskResolveTheirs      kittui.TextID = "ask.resolvetheirs"
	textAskResolveWorking     kittui.TextID = "ask.resolveworking"
	textWhatResolveMine       kittui.TextID = "what.resolvemine"
	textWhatResolveTheirs     kittui.TextID = "what.resolvetheirs"
	textWhatResolveWorking    kittui.TextID = "what.resolveworking"
	textDoneResolved          kittui.TextID = "done.resolved"
	textTitleCommitMerge      kittui.TextID = "title.commitmerge"
	textAskCommitMerge        kittui.TextID = "ask.commitmerge"
	textWhatCommitMergeRemote kittui.TextID = "what.commitmergeremote"
	textWhatCommitMergeLocal  kittui.TextID = "what.commitmergelocal"
	textDoneMergeCommitted    kittui.TextID = "done.mergecommitted"
	textRefusedMergeChanged   kittui.TextID = "stackchanges.refusedmergechanged"
	textRefusedMergeRun       kittui.TextID = "stackchanges.refusedmergerun"
	textRefusedMarkers        kittui.TextID = "stackchanges.refusedmarkers"
	textRefusedUnresolved     kittui.TextID = "stackchanges.refusedunresolved"
	textRefusedNotMerge       kittui.TextID = "stackchanges.refusednotmerge"
)

func stackChangesResolveEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyTakeMine:     "take mine",
		textKeyTakeTheirs:   "take theirs",
		textKeyEditConflict: "edit",
		textKeyCommitMerge:  "commit merge",
		textMergeOpen: "%s. The paths marked ! are not merged. For the marked path, %s takes mine (the checked-out branch), %s takes theirs " +
			"(the merged branch) and %s edits the file by hand. When none is left, %s commits the merge. %s aborts it instead.",
		textMergeReady:        "%s. Every path is settled: %s commits the merge and pushes it to the remote. %s aborts it instead.",
		textTitleResolve:      "Resolve a conflict",
		textAskResolveMine:    "Resolve %s with mine, the file of the checked-out branch?",
		textAskResolveTheirs:  "Resolve %s with theirs, the file of the merged branch?",
		textAskResolveWorking: "Resolve %s with the file as you edited it?",
		textWhatResolveMine: "The file in the folder is replaced by the one of the checked-out branch. A branch without that file deletes it. " +
			"Edits in the file are lost. Abort conflict takes the whole merge back.",
		textWhatResolveTheirs: "The file in the folder is replaced by the one of the merged branch. A branch without that file deletes it. " +
			"Edits in the file are lost. Abort conflict takes the whole merge back.",
		textWhatResolveWorking: "The file is taken as it stands in the folder. It must have no conflict markers left. Nothing is committed yet.",
		textDoneResolved:       "Resolved %s.",
		textTitleCommitMerge:   "Commit the merge",
		textAskCommitMerge:     "Commit the merge of %s into %s in %s?",
		textWhatCommitMergeRemote: "Qatlas Host checks that every stack of the folder still loads and that no secret goes along, commits the merge " +
			"with both parents and pushes it to the remote. The push cannot be undone, and there is no undo for the commit afterwards. " +
			"The stacks run again at once.",
		textWhatCommitMergeLocal: "Qatlas Host checks that every stack of the folder still loads and that no secret goes along, and commits the " +
			"merge with both parents. The folder has no remote, so nothing is pushed. The stacks run again at once.",
		textDoneMergeCommitted: "Committed the merge in %s as %s.",
		textRefusedMergeChanged: "Nothing was changed: the merge or the file is no longer the one that was shown. The list is read again: " +
			"check it and try again.",
		textRefusedMergeRun:   "Nothing was changed: a run of a stack of the folder is under way. Try again when it has ended.",
		textRefusedMarkers:    "Nothing was changed: %s still has conflict markers. Edit it again and remove them, or take mine or theirs.",
		textRefusedUnresolved: "Nothing was committed: a path of the merge is not settled yet. The list is read again.",
		textRefusedNotMerge:   "Nothing was changed: only an open merge can be settled here. Abort the conflict instead.",
	}
}

func stackChangesResolveGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyTakeMine:     "Meins nehmen",
		textKeyTakeTheirs:   "Ihres nehmen",
		textKeyEditConflict: "Bearbeiten",
		textKeyCommitMerge:  "Merge committen",
		textMergeOpen: "%s. Die mit ! markierten Pfade sind nicht gemergt. Für den markierten Pfad nimmt %s meins (den ausgecheckten Zweig), " +
			"%s ihres (den gemergten Zweig) und %s bearbeitet die Datei von Hand. Ist keiner mehr offen, committet %s den Merge. " +
			"%s bricht ihn stattdessen ab.",
		textMergeReady:        "%s. Jeder Pfad ist erledigt: %s committet den Merge und pusht ihn ins Remote. %s bricht ihn stattdessen ab.",
		textTitleResolve:      "Konflikt lösen",
		textAskResolveMine:    "%s mit meinem Stand lösen, der Datei des ausgecheckten Zweigs?",
		textAskResolveTheirs:  "%s mit ihrem Stand lösen, der Datei des gemergten Zweigs?",
		textAskResolveWorking: "%s mit der Datei lösen, wie du sie bearbeitet hast?",
		textWhatResolveMine: "Die Datei im Ordner wird durch die des ausgecheckten Zweigs ersetzt, ein Zweig ohne diese Datei löscht sie. " +
			"Änderungen in der Datei sind verloren. Konflikt abbrechen nimmt den ganzen Merge zurück.",
		textWhatResolveTheirs: "Die Datei im Ordner wird durch die des gemergten Zweigs ersetzt, ein Zweig ohne diese Datei löscht sie. " +
			"Änderungen in der Datei sind verloren. Konflikt abbrechen nimmt den ganzen Merge zurück.",
		textWhatResolveWorking: "Die Datei wird so genommen, wie sie im Ordner steht. Konfliktmarken dürfen nicht mehr darin stehen. " +
			"Noch wird nichts committet.",
		textDoneResolved:     "%s gelöst.",
		textTitleCommitMerge: "Den Merge committen",
		textAskCommitMerge:   "Den Merge von %s in %s in %s committen?",
		textWhatCommitMergeRemote: "Qatlas Host prüft, dass jeder Stack des Ordners noch lädt und kein Secret mitgeht, committet den Merge mit " +
			"beiden Eltern und pusht ihn ins Remote. Der Push lässt sich nicht rückgängig machen, und danach gibt es kein Undo für den " +
			"Commit. Die Stacks laufen sofort wieder.",
		textWhatCommitMergeLocal: "Qatlas Host prüft, dass jeder Stack des Ordners noch lädt und kein Secret mitgeht, und committet den Merge " +
			"mit beiden Eltern. Der Ordner hat kein Remote, es wird nichts gepusht. Die Stacks laufen sofort wieder.",
		textDoneMergeCommitted: "Merge in %s als %s committet.",
		textRefusedMergeChanged: "Nichts wurde geändert: Der Merge oder die Datei ist nicht mehr der, der gezeigt wurde. Die Liste wird " +
			"neu gelesen: Prüfe sie und versuche es erneut.",
		textRefusedMergeRun: "Nichts wurde geändert: Ein Lauf eines Stacks des Ordners ist im Gang. Versuche es erneut, wenn er beendet ist.",
		textRefusedMarkers: "Nichts wurde geändert: %s hat noch Konfliktmarken. Bearbeite die Datei erneut und entferne sie, oder nimm " +
			"meins oder ihres.",
		textRefusedUnresolved: "Nichts wurde committet: Ein Pfad des Merge ist noch nicht erledigt. Die Liste wird neu gelesen.",
		textRefusedNotMerge:   "Nichts wurde geändert: Nur ein offener Merge lässt sich hier lösen. Brich den Konflikt stattdessen ab.",
	}
}

// The conflict texts of the view are the abort and the resolution together, registered in one step.
func stackChangesConflictEnglish() map[kittui.TextID]string {
	return mergeTexts(stackChangesAbortEnglish(), stackChangesResolveEnglish())
}

func stackChangesConflictGerman() map[kittui.TextID]string {
	return mergeTexts(stackChangesAbortGerman(), stackChangesResolveGerman())
}
