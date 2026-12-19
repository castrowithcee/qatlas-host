package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of Deployment > Changes and of the commit of the chosen groups.
const (
	textAreaChanges     kittui.TextID = "area.changes"
	textKeyTickReady    kittui.TextID = "key.tickready"
	textKeyChgFolder    kittui.TextID = "key.changes.folder"
	textKeyChgFiles     kittui.TextID = "key.changes.files"
	textColChgFiles     kittui.TextID = "col.changes.files"
	textChgOther        kittui.TextID = "changes.other"
	textChgReady        kittui.TextID = "changes.ready"
	textChgConflict     kittui.TextID = "changes.conflict"
	textChgRun          kittui.TextID = "changes.run"
	textChgUnreadable   kittui.TextID = "changes.unreadable"
	textChgNotRegular   kittui.TextID = "changes.notregular"
	textChgSecretLike   kittui.TextID = "changes.secret"
	textChgTooMany      kittui.TextID = "changes.toomany"
	textChgUnread       kittui.TextID = "changes.unread"
	textChgCut          kittui.TextID = "changes.cut"
	textChgUnderWay     kittui.TextID = "changes.underway"
	textChgReadyHint    kittui.TextID = "changes.hint.ready"
	textChgSharedHint   kittui.TextID = "changes.hint.shared"
	textChgOtherHint    kittui.TextID = "changes.hint.other"
	textChgHeldHint     kittui.TextID = "changes.hint.held"
	textChgNotReady     kittui.TextID = "changes.notready"
	textChgNoneReady    kittui.TextID = "changes.noneready"
	textChgNoneTicked   kittui.TextID = "changes.noneticked"
	textChgUnticked     kittui.TextID = "changes.unticked"
	textTitleRollout    kittui.TextID = "title.rollout"
	textAskRollout      kittui.TextID = "ask.rollout"
	textAskRolloutOne   kittui.TextID = "ask.rolloutone"
	textWhatRollout     kittui.TextID = "what.rollout"
	textRollDone        kittui.TextID = "rollout.done"
	textRollChecking    kittui.TextID = "rollout.checking"
	textRollCommitting  kittui.TextID = "rollout.committing"
	textRollNoRun       kittui.TextID = "rollout.norun"
	textRollUnknown     kittui.TextID = "rollout.unknown"
	textRollInterrupted kittui.TextID = "rollout.interrupted"
	textRollNotStarted  kittui.TextID = "rollout.notstarted"
	textRollCommit      kittui.TextID = "rollout.commit"
	textRollRun         kittui.TextID = "rollout.run"
	textRollGroups      kittui.TextID = "rollout.groups"
	textRollNotice      kittui.TextID = "rollout.notice"
	// textTitleRolloutDone is the message at the end of a commit whose progress is not in front.
	textTitleRolloutDone kittui.TextID = "title.rolloutdone"
	textAnswerResult     kittui.TextID = "answer.result"
	textQuitRollout      kittui.TextID = "quit.rollout"
	textQuitRolloutNote  kittui.TextID = "quit.rolloutnote"
)

var changesPageTexts = map[kittui.TextID][2]string{
	textAreaChanges:   {"Changes", "Änderungen"},
	textKeyTickReady:  {"all ready", "alle bereiten"},
	textKeyChgFolder:  {"folder", "Ordner"},
	textKeyChgFiles:   {"files", "Dateien"},
	textColChgFiles:   {"files", "Dateien"},
	textChgOther:      {"Other files", "Andere Dateien"},
	textChgReady:      {"ready", "bereit"},
	textChgConflict:   {"conflict open", "Konflikt offen"},
	textChgRun:        {"run under way", "Lauf im Gang"},
	textChgUnreadable: {"does not load", "lädt nicht"},
	textChgNotRegular: {"no regular file", "keine normale Datei"},
	textChgSecretLike: {"looks like a secret", "sieht nach Secret aus"},
	textChgTooMany:    {"too many files", "zu viele Dateien"},
	textChgUnread:     {"The changes of %s could not be read: %s", "Die Änderungen von %s waren nicht lesbar: %s"},
	textChgCut: {"The list is cut, more changes are waiting. They show once some of these are committed.",
		"Die Liste ist gekürzt, es gibt weitere Änderungen. Sie erscheinen, sobald einige von diesen committet sind."},
	textChgUnderWay: {"%s is under way, {commit} shows the progress.", "%s läuft, {commit} zeigt den Fortschritt."},
	textChgReadyHint: {"{commit} commits these files as one commit, pushes it where the folder has a remote, and rolls the stack out.",
		"{commit} committet diese Dateien als einen Commit, pusht ihn bei einem Ordner mit Remote und rollt den Stack aus."},
	textChgSharedHint: {"These stacks share a changed file, so they are committed together.",
		"Diese Stacks teilen eine geänderte Datei und werden daher zusammen committet."},
	textChgOtherHint: {"These files belong to no stack. Their commit starts no run.",
		"Diese Dateien gehören zu keinem Stack. Ihr Commit startet keinen Lauf."},
	textChgHeldHint: {"{changes} opens the folder, where a change is discarded and a conflict settled.",
		"{changes} öffnet den Ordner. Dort lässt sich eine Änderung verwerfen und ein Konflikt lösen."},
	textChgNotReady:   {"%s cannot be ticked: %s.", "%s lässt sich nicht anhaken: %s."},
	textChgNoneReady:  {"No change is ready.", "Keine Änderung ist bereit."},
	textChgNoneTicked: {"Tick at least one change that is ready.", "Hake mindestens eine Änderung an, die bereit ist."},
	textChgUnticked:   {"Changed or no longer ready, so no longer ticked: %s.", "Geändert oder nicht mehr bereit, daher nicht mehr angehakt: %s."},
	textTitleRollout:  {"Commit and roll out", "Committen und ausrollen"},
	textAskRollout: {"Commit %d changes one after the other and roll each out?",
		"%d Änderungen nacheinander committen und jede ausrollen?"},
	textAskRolloutOne: {"Commit %s and roll it out?", "%s committen und ausrollen?"},
	textWhatRollout: {"Each entry gets a commit of its own, which is pushed where the folder has a remote. The next one starts when its run has ended. A stack that fails is taken back and the rest goes on. After a push that fails the rest of that folder does not start. An entry that changed meanwhile is left out.",
		"Jeder Eintrag bekommt einen eigenen Commit, der bei einem Ordner mit Remote gepusht wird. Der nächste beginnt, wenn der Lauf beendet ist. Ein gescheiterter Stack wird zurückgenommen, die übrigen laufen weiter. Nach einem gescheiterten Push beginnt der Rest dieses Ordners nicht. Ein inzwischen geänderter Eintrag wird ausgelassen."},
	textRollDone:         {"finished: %d succeeded, %d not", "beendet: %d erfolgreich, %d nicht"},
	textRollChecking:     {"checking", "wird geprüft"},
	textRollCommitting:   {"committing", "wird committet"},
	textRollNoRun:        {"committed, no run", "committet, kein Lauf"},
	textRollUnknown:      {"unknown", "unbekannt"},
	textRollInterrupted:  {"interrupted", "unterbrochen"},
	textRollNotStarted:   {"not started", "nicht begonnen"},
	textRollCommit:       {"Commit %s", "Commit %s"},
	textRollRun:          {"Run %s", "Lauf %s"},
	textRollGroups:       {"%d changes", "%d Änderungen"},
	textRollNotice:       {"The commit has ended: %d succeeded, %d not.", "Das Committen ist beendet: %d erfolgreich, %d nicht."},
	textTitleRolloutDone: {"Commit finished", "Committen beendet"},
	textAnswerResult:     {"show result", "Ergebnis zeigen"},
	textQuitRollout: {"Under way: %s. Quitting ends the command. A commit already made is still rolled out by the deploy service.",
		"Im Gang: %s. Das Beenden bricht den Befehl ab. Einen schon erstellten Commit rollt der Deploy-Dienst trotzdem aus."},
	textQuitRolloutNote: {"Under way at the end: %s. qhost source changes shows what is still not committed, and qhost stack runs what was rolled out.",
		"Beim Beenden im Gang: %s. qhost source changes zeigt, was noch nicht committet ist, und qhost stack runs, was ausgerollt wurde."},
}

func changesPageEnglish() map[kittui.TextID]string { return pickTexts(changesPageTexts, 0) }
func changesPageGerman() map[kittui.TextID]string  { return pickTexts(changesPageTexts, 1) }

// changesPageKeys is the action of the page beside commit and the view of the folder.
func changesPageKeys() []kittui.Action {
	return []kittui.Action{act(actTickReady, kittui.LevelLetter, textKeyTickReady, "a")}
}
