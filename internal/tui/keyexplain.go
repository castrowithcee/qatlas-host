package tui

import (
	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The groups of the action overview, in the order they first appear in keyNotes.
const (
	groupMove     kittui.TextID = "keygroup.move"
	groupStacks   kittui.TextID = "keygroup.stacks"
	groupContain  kittui.TextID = "keygroup.containers"
	groupLogs     kittui.TextID = "keygroup.logs"
	groupFiles    kittui.TextID = "keygroup.files"
	groupSettings kittui.TextID = "keygroup.settings"
	groupProposal kittui.TextID = "keygroup.proposals"
	groupAnswers  kittui.TextID = "keygroup.answers"
	groupHelp     kittui.TextID = "keygroup.help"
)

// keyNote is the group and the one-sentence explanation, English and German, of an own action of the key table.
// Standard actions of the kit bring theirs.
type keyNote struct {
	action kittui.ActionID
	group  kittui.TextID
	en, de string
}

var keyGroupNames = map[kittui.TextID][2]string{
	groupMove:     {"Moving and choosing", "Bewegen und wählen"},
	groupStacks:   {"Stack actions", "Stack-Aktionen"},
	groupContain:  {"Containers", "Container"},
	groupLogs:     {"Logs and diagnosis", "Logs und Diagnose"},
	groupFiles:    {"Folders and files", "Ordner und Dateien"},
	groupSettings: {"Settings and setup", "Einstellungen und Einrichtung"},
	groupProposal: {"Proposals", "Vorschläge"},
	groupAnswers:  {"Answers", "Antworten"},
	groupHelp:     {"Help", "Hilfe"},
}

var keyNotes = []keyNote{
	{actUp, groupMove, "Moves the selection up.", "Bewegt die Auswahl nach oben."},
	{actDown, groupMove, "Moves the selection down.", "Bewegt die Auswahl nach unten."},
	{actLeft, groupMove, "Moves to the previous tab or value.", "Wechselt zum vorigen Tab oder Wert."},
	{actRight, groupMove, "Moves to the next tab or value.", "Wechselt zum nächsten Tab oder Wert."},
	{actFirst, groupMove, "Jumps to the first entry.", "Springt zum ersten Eintrag."},
	{actLast, groupMove, "Jumps to the last entry.", "Springt zum letzten Eintrag."},
	{actPageUp, groupMove, "Moves the selection up by a page.", "Bewegt die Auswahl um eine Seite nach oben."},
	{actPageDown, groupMove, "Moves the selection down by a page.", "Bewegt die Auswahl um eine Seite nach unten."},
	{actEnter, groupMove, "Opens or confirms the selected entry.", "Öffnet oder bestätigt den gewählten Eintrag."},
	{actArea, groupMove, "Opens the area with that number.", "Öffnet den Bereich mit dieser Nummer."},
	{actNext, groupMove, "Moves to the next field of the form.", "Wechselt zum nächsten Feld des Formulars."},
	{actPrev, groupMove, "Moves to the previous field of the form.", "Wechselt zum vorigen Feld des Formulars."},
	{actToggle, groupMove, "Ticks or unticks the selected entry.", "Setzt oder entfernt das Häkchen am gewählten Eintrag."},
	{actStackDetail, groupMove, "Opens the detail of the stack this entry belongs to.", "Öffnet das Detail des Stacks, zu dem dieser Eintrag gehört."},
	{actWork, groupHelp, "Lists the work under way and how the last work ended.", "Listet die laufende Arbeit und wie die letzte Arbeit endete."},
	{actOutline, groupHelp, "Shows or hides the outline of the help topics.", "Zeigt oder verbirgt die Gliederung der Hilfethemen."},

	{actDeploy, groupStacks, "Rolls out the stack from its repository right away.", "Rollt den Stack sofort aus seinem Repository aus."},
	{actPause, groupStacks, "Stops the stack from being updated until you lift the pause.", "Hält den Stack von Updates ab, bis du die Pause aufhebst."},
	{actUnpause, groupStacks, "Lets the stack be updated again.", "Lässt den Stack wieder aktualisieren."},
	{actPin, groupStacks, "Keeps the stack on its current version.", "Hält den Stack auf seiner aktuellen Version."},
	{actUnpin, groupStacks, "Lets the stack move to newer versions again.", "Lässt den Stack wieder auf neuere Versionen wechseln."},
	{actResume, groupStacks, "Takes the stack back into regular updates after a failed one.", "Nimmt den Stack nach einem fehlgeschlagenen Update wieder in die regelmäßigen Updates auf."},
	{actUpdate, groupStacks, "Moves the stack to the newest versions its rules allow.", "Setzt den Stack auf die neuesten Versionen, die seine Regeln erlauben."},
	{actCheck, groupStacks, "Looks for newer images of the stack at the registries.", "Sucht in den Registries nach neueren Images des Stacks."},
	{actCheckAll, groupStacks, "Looks for newer images of all stacks of every engine at the registries.", "Sucht in den Registries nach neueren Images aller Stacks jeder Engine."},
	{actRollback, groupStacks, "Returns the stack to the state before its last update.", "Setzt den Stack auf den Stand vor seinem letzten Update zurück."},
	{actRestore, groupStacks, "Brings back the data of a backup of the stack.", "Stellt die Daten einer Sicherung des Stacks wieder her."},
	{actMajor, groupStacks, "Updates the stack once to the newest version, without changing its rules.", "Aktualisiert den Stack einmal auf die neueste Version, ohne seine Regeln zu ändern."},
	{actPromote, groupStacks, "Takes the versions of another stack over into this one.", "Übernimmt die Versionen eines anderen Stacks in diesen."},
	{actDataDirs, groupStacks, "Creates the data directories the stack is missing.", "Legt die Datenverzeichnisse an, die dem Stack fehlen."},

	{actStackStart, groupContain, "Starts all containers of the stack.", "Startet alle Container des Stacks."},
	{actStackStop, groupContain, "Stops all containers of the stack.", "Stoppt alle Container des Stacks."},
	{actCancelRun, groupStacks, "Ends the run of the stack that is going, and rolls the stack back if the run already changed it.", "Beendet den laufenden Lauf des Stacks und rollt den Stack zurück, falls der Lauf ihn schon verändert hat."},
	{actStackRestart, groupContain, "Restarts all containers of the stack.", "Startet alle Container des Stacks neu."},
	{actContainerLogs, groupContain, "Shows the output of the container, or of the whole stack.", "Zeigt die Ausgabe des Containers oder des ganzen Stacks."},

	{actServiceLog, groupLogs, "Shows the log of the deploy service.", "Zeigt das Log des Deploy-Dienstes."},
	{actLogLevel, groupLogs, "Chooses the lowest level the log shows.", "Wählt die niedrigste Stufe, die das Log zeigt."},
	{actSaveLog, groupLogs, "Saves the lines of the log as a file.", "Speichert die Zeilen des Logs als Datei."},
	{actDiagnose, groupLogs, "Writes a package with the data needed to find a fault.", "Schreibt ein Paket mit den Daten, die zur Fehlersuche nötig sind."},
	{kittui.ActionLogFollow, groupLogs, "Keeps the view on the newest line as new ones arrive.", "Hält die Ansicht auf der neuesten Zeile, wenn neue eintreffen."},
	{kittui.ActionLogNextMatch, groupLogs, "Jumps to the next match of the search.", "Springt zum nächsten Treffer der Suche."},
	{kittui.ActionLogPrevMatch, groupLogs, "Jumps to the previous match of the search.", "Springt zum vorigen Treffer der Suche."},
	{kittui.ActionLogWrap, groupLogs, "Wraps long lines or cuts them off.", "Bricht lange Zeilen um oder schneidet sie ab."},
	{kittui.ActionLogTimestamps, groupLogs, "Shows or hides the time column.", "Zeigt oder verbirgt die Zeitspalte."},
	{kittui.ActionLogFilter, groupLogs, "Limits the log to a period.", "Begrenzt das Log auf einen Zeitraum."},
	{kitview.ActionRepair, groupLogs, "Repairs the failed check, after asking.", "Behebt die fehlgeschlagene Prüfung, nach Rückfrage."},

	{actFiles, groupFiles, "Opens the files of the stack folder.", "Öffnet die Dateien des Stack-Ordners."},
	{actRemote, groupFiles, "Gives the folder a remote repository to roll out from.", "Gibt dem Ordner ein Remote-Repository, aus dem ausgerollt wird."},
	{actRekey, groupFiles, "Replaces the pinned host key of the git server after it changed.", "Ersetzt den angehefteten Hostschlüssel des Git-Servers, nachdem er sich geändert hat."},
	{actSecure, groupFiles, "Makes the folder safe to keep in a git repository.", "Macht den Ordner sicher für die Ablage in einem Git-Repository."},
	{actFollow, groupFiles, "Moves the branch to the remote when it has commits the remote lacks, and keeps them under a ref.", "Setzt den Zweig auf den Remote, wenn er Commits hat, die dem Remote fehlen, und sichert sie unter einem Ref."},
	{actMerge, groupFiles, "Merges the remote into the commits the remote lacks and pushes the merge, when they do not conflict.", "Mergt den Remote in die Commits, die ihm fehlen, und pusht den Merge, wenn sie nicht kollidieren."},
	{actChanges, groupFiles, "Lists the files of the folder that differ from the repository.", "Listet die Dateien des Ordners, die vom Repository abweichen."},
	{actCommit, groupFiles, "Saves the changes of the folder as a commit.", "Sichert die Änderungen des Ordners als Commit."},
	{actAbort, groupFiles, "Aborts the open merge or other operation, after asking.", "Bricht den offenen Merge oder eine andere Operation ab, nach Rückfrage."},
	{actTakeMine, groupFiles, "Settles the marked conflict file of an open merge with the checked-out branch, after asking.", "Löst die markierte Konfliktdatei eines offenen Merge mit dem ausgecheckten Zweig, nach Rückfrage."},
	{actTakeTheirs, groupFiles, "Settles the marked conflict file of an open merge with the merged branch, after asking.", "Löst die markierte Konfliktdatei eines offenen Merge mit dem gemergten Zweig, nach Rückfrage."},
	{actEditConflict, groupFiles, "Edits the marked conflict file in the editor, then settles it with the result, after asking.", "Bearbeitet die markierte Konfliktdatei im Editor und löst sie dann mit dem Ergebnis, nach Rückfrage."},
	{actCommitMerge, groupFiles, "Commits the open merge once every file is settled and pushes it, after asking.", "Committet den offenen Merge, sobald jede Datei gelöst ist, und pusht ihn, nach Rückfrage."},
	{actHistory, groupFiles, "Lists the earlier commits of the folder.", "Listet die früheren Commits des Ordners."},
	{actShowCommit, groupFiles, "Shows what the chosen commit changed.", "Zeigt, was der gewählte Commit geändert hat."},
	{kittui.ActionTextNumbers, groupFiles, "Shows or hides the line numbers.", "Zeigt oder verbirgt die Zeilennummern."},
	{kittui.ActionTextReveal, groupFiles, "Reveals or masks the hidden values.", "Deckt die verborgenen Werte auf oder maskiert sie."},

	{actFetch, groupSettings, "Reads the repository of the stack again right away.", "Liest das Repository des Stacks sofort neu ein."},
	{actTest, groupSettings, "Sends a test message through the chosen channel.", "Sendet eine Testnachricht über den gewählten Kanal."},
	{actInstance, groupSettings, "Chooses the deploy service these settings belong to.", "Wählt den Deploy-Dienst, zu dem diese Einstellungen gehören."},
	{actBackup, groupSettings, "Opens the backup settings of the stack.", "Öffnet die Sicherungseinstellungen des Stacks."},
	{actCompose, groupSettings, "Opens the compose file settings of the stack.", "Öffnet die Compose-Einstellungen des Stacks."},
	{actCheckForm, groupSettings, "Opens the checks that decide whether the stack runs well.", "Öffnet die Prüfungen, die entscheiden, ob der Stack gut läuft."},
	{actCheckProbe, groupSettings, "Asks the container of the stack once for the chosen suggested check and shows only the status and whether the texts were found.", "Fragt den Container des Stacks einmal mit der gewählten vorgeschlagenen Prüfung ab und zeigt nur den Status und ob die Texte gefunden wurden."},
	{actRemoveSettings, groupSettings, "Removes all settings of the stack after asking.", "Entfernt alle Einstellungen des Stacks, nach Rückfrage."},
	{actHookAdd, groupSettings, "Adds a command that runs at a step of the stack's update.", "Fügt einen Befehl hinzu, der bei einem Schritt des Stack-Updates läuft."},
	{actHookRemove, groupSettings, "Removes the chosen command.", "Entfernt den gewählten Befehl."},
	{actGrantAdd, groupSettings, "Allows a user to run an action on the stack.", "Erlaubt einem Benutzer, eine Aktion auf dem Stack auszuführen."},
	{actGrantRemove, groupSettings, "Withdraws the permission of a user.", "Nimmt die Erlaubnis eines Benutzers zurück."},
	{actMoveUp, groupSettings, "Moves the chosen entry one place up.", "Verschiebt den gewählten Eintrag um eine Stelle nach oben."},
	{actMoveDown, groupSettings, "Moves the chosen entry one place down.", "Verschiebt den gewählten Eintrag um eine Stelle nach unten."},
	{actSetupDeploy, groupSettings, "Sets up the deploy service that rolls out the stacks.", "Richtet den Deploy-Dienst ein, der die Stacks ausrollt."},

	{actApprove, groupProposal, "Accepts the proposal so it is carried out.", "Nimmt den Vorschlag an, damit er ausgeführt wird."},
	{actReject, groupProposal, "Turns the proposal down.", "Lehnt den Vorschlag ab."},

	{actYes, groupAnswers, "Confirms the question.", "Bestätigt die Frage."},
	{actNo, groupAnswers, "Declines the question.", "Lehnt die Frage ab."},
	{actWithRemote, groupAnswers, "Adds the folder together with the repository at an address, or clones a repository into a missing or empty folder.", "Fügt den Ordner zusammen mit dem Repository unter einer Adresse hinzu oder klont ein Repository in einen fehlenden oder leeren Ordner."},
	{actChoose, groupAnswers, "Lets you pick which files of the folder to include.", "Lässt dich wählen, welche Dateien des Ordners aufgenommen werden."},
	{actRollbackData, groupAnswers, "Returns the data of the stack as well as its version.", "Setzt neben der Version auch die Daten des Stacks zurück."},
	{actRollbackKeep, groupAnswers, "Returns the version only and keeps the data as it is.", "Setzt nur die Version zurück und lässt die Daten, wie sie sind."},
	{actRootless, groupAnswers, "Sets the service up for a rootless engine.", "Richtet den Dienst für eine rootless Engine ein."},
	{actShowLog, groupAnswers, "Shows the log of the runs just started.", "Zeigt das Log der eben gestarteten Läufe."},
	{actShowChanges, groupAnswers, "Opens the uncommitted changes of the stack folder.", "Öffnet die nicht committeten Änderungen des Stack-Ordners."},
}

// explainID is the catalog text of the sentence of an action.
func explainID(a kittui.ActionID) kittui.TextID { return kittui.TextID("explain." + string(a)) }

// addKeyNotes sets Explain and Group on the own actions of table; actions without a note keep theirs.
func addKeyNotes(table []kittui.Action) []kittui.Action {
	notes := make(map[kittui.ActionID]keyNote, len(keyNotes))
	for _, n := range keyNotes {
		notes[n.action] = n
	}
	for i, a := range table {
		if n, ok := notes[a.ID]; ok {
			table[i].Explain, table[i].Group = explainID(a.ID), n.group
		}
	}
	return table
}

// keyNoteTexts returns the sentences and group names in one language.
func keyNoteTexts(lang i18n.Lang) map[kittui.TextID]string {
	pick := func(en, de string) string {
		if lang == i18n.German {
			return de
		}
		return en
	}
	c := map[kittui.TextID]string{}
	for _, n := range keyNotes {
		c[explainID(n.action)] = pick(n.en, n.de)
	}
	for id, names := range keyGroupNames {
		c[id] = pick(names[0], names[1])
	}
	return c
}
