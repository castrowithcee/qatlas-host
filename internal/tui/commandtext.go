package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of the command line that are not per command, and the table of the commands. A name text holds the
// name and then its aliases, separated by "|".
const (
	textCmdOpenArea kittui.TextID = "cmd.openarea"
	textCmdNotHere  kittui.TextID = "cmd.nothere"
	textCmdArea     kittui.TextID = "cmd.area"
	textCmdTab      kittui.TextID = "cmd.tab"
	// textCmdSettings opens the settings where the person left them, textCmdSection at one section.
	textCmdSettings kittui.TextID = "cmd.settings"
	textCmdSection  kittui.TextID = "cmd.section"
	// textCmdVault are the names of what a section holds beside its title.
	textCmdVault kittui.TextID = "cmd.vault"
	// textCmdOpenDetail is the reason of a command of the stack detail elsewhere.
	textCmdOpenDetail kittui.TextID = "cmd.opendetail"
)

// commandRow is one command: the action it runs, the area or the list of Deployment where that action usually
// acts, and its names and description in English and in German.
type commandRow struct {
	id                     kittui.ActionID
	home                   kittui.AreaID
	en, enDesc, de, deDesc string
}

var commandRows = []commandRow{
	{actReload, "", "reload", "Read everything from the service again", "neu laden|reload", "Alles erneut vom Dienst lesen"},
	{actSearch, "", "search", "Search the rows of the list", "suchen|search", "Die Zeilen der Liste durchsuchen"},
	{kittui.ActionInbox, "", "messages", "Show the messages with their details", "meldungen|messages", "Die Meldungen mit ihren Einzelheiten zeigen"},
	{actMenu, "", "menu|all areas", "Show all areas and their pages to choose one", "menü|menu|alle bereiche",
		"Alle Bereiche und ihre Seiten zur Wahl zeigen"},
	{actStackOnly, areaRuns, "stack filter", "Limit the runs to the stack marked in Stacks, or lift the limit",
		"stack-filter|stack filter", "Die Läufe auf den in Stacks markierten Stack begrenzen oder die Grenze aufheben"},
	{actUpdate, areaStacks, "update stacks", "Update the marked or ticked stacks", "stacks aktualisieren|update stacks", "Die markierten oder angehakten Stacks aktualisieren"},
	{actSelfUpdate, "", "update qatlas host|update qhost", "Check for a newer version of Qatlas Host and install it", "qatlas host aktualisieren|qhost aktualisieren|update qatlas host|update qhost", "Nach einer neueren Version von Qatlas Host suchen und sie installieren"},
	{actDeploy, areaStacks, "deploy", "Roll out the marked or ticked stacks", "ausrollen|deploy", "Die markierten oder angehakten Stacks ausrollen"},
	{actPause, areaStacks, "pause", "Pause the marked or ticked stacks", "pausieren|pause", "Die markierten oder angehakten Stacks pausieren"},
	{actUnpause, areaStacks, "unpause", "End the pause of the marked or ticked stacks", "pause beenden|unpause", "Die Pause der markierten oder angehakten Stacks beenden"},
	{actPin, areaStacks, "pin", "Pin the marked or ticked stacks on their versions", "festhalten|pin", "Die markierten oder angehakten Stacks auf ihren Versionen festhalten"},
	{actUnpin, areaStacks, "unpin", "Release the pin of the marked or ticked stacks", "festhalten aufheben|unpin", "Das Festhalten der markierten oder angehakten Stacks aufheben"},
	{actResume, areaStacks, "resume", "Resume the marked or ticked stacks after a failed update", "wiederaufnehmen|resume", "Die markierten oder angehakten Stacks nach einem fehlgeschlagenen Update wiederaufnehmen"},
	{actCheck, areaStacks, "check registries|check", "Check the registries for the marked or ticked stacks", "registries prüfen|check registries|check", "Die Registries für die markierten oder angehakten Stacks prüfen"},
	{actCheckAll, areaStacks, "check all", "Check the registries for all stacks of all engines", "alle prüfen|check all", "Die Registries für alle Stacks aller Engines prüfen"},
	{actStackStart, areaStacks, "start stack|start", "Start the containers of the marked or ticked stacks", "stack starten|start", "Die Container der markierten oder angehakten Stacks starten"},
	{actStackStop, areaStacks, "stop stack|stop", "Stop the containers of the marked or ticked stacks", "stack stoppen|stop", "Die Container der markierten oder angehakten Stacks stoppen"},
	{actStackRestart, areaStacks, "restart stack|restart", "Restart the containers of the marked or ticked stacks", "stack neu starten|restart", "Die Container der markierten oder angehakten Stacks neu starten"},
	{actFetch, areaStacks, "fetch", "Fetch the marked folder from its remote now", "abrufen|fetch", "Den markierten Ordner jetzt von seinem Remote abrufen"},
	{actRemote, areaStacks, "add remote", "Give the marked local folder a remote", "remote hinzufügen|add remote", "Dem markierten lokalen Ordner ein Remote geben"},
	{actRekey, areaStacks, "host key|rekey", "Replace the pinned host key of the marked folder after it changed", "hostschlüssel|rekey", "Den angehefteten Hostschlüssel des markierten Ordners nach einer Änderung ersetzen"},
	{actSecure, areaStacks, "secure", "Make the .git of the marked folder root-only", "absichern|secure", "Das .git des markierten Ordners nur für root beschreibbar machen"},
	{actDoctor, "", "doctor", "Check the host and show what is wrong, with repairs", "doctor|zustand prüfen",
		"Den Zustand des Hosts prüfen und Reparaturen anbieten"},
	{actAdd, "", "add", "Add an entry in this view", "hinzufügen|add", "In dieser Ansicht einen Eintrag hinzufügen"},
	{actRemove, "", "remove", "Remove the marked entry", "entfernen|remove", "Den markierten Eintrag entfernen"},
	{actEdit, "", "edit|edit conflict", "Change the marked entry", "ändern|edit|konflikt bearbeiten", "Den markierten Eintrag ändern"},
	{actRename, "", "rename", "Rename the marked entry", "umbenennen|rename", "Den markierten Eintrag umbenennen"},
	{actCopy, "", "copy", "Copy the marked entry", "kopieren|copy", "Den markierten Eintrag kopieren"},
	{actTest, "", "send test", "Send a test notification", "test senden|send test", "Eine Testbenachrichtigung senden"},
	{actSave, "", "save", "Save the open form", "speichern|save", "Das offene Formular speichern"},
	{actRollback, areaRuns, "rollback", "Return a stack to the state before an update run", "zurücksetzen|rollback", "Einen Stack auf den Stand vor einem Update-Lauf zurücksetzen"},
	{actRestore, areaDetail, "restore backup", "Choose a backup of the stack to restore", "backup einspielen|restore backup", "Ein Backup des Stacks zum Einspielen wählen"},
	{actOpenPort, areaDetail, "open port", "Open a port of the stack that the firewall blocks", "port freigeben|open port", "Einen Port des Stacks freigeben, den die Firewall sperrt"},
	{actDataDirs, areaDetail, "create data directories", "Create the missing data directories of the stack", "datenordner anlegen|create data directories", "Die fehlenden Datenordner des Stacks anlegen"},
	{actContainerLogs, areaContainers, "container log", "Open the output of the marked container", "container-log|container log", "Die Ausgabe des markierten Containers öffnen"},
	{actAdoptMulti, areaContainers, "adopt several", "Choose a source and a table of the foreign projects to move into it", "mehrere übernehmen|adopt several", "Eine Quelle und eine Tabelle der fremden Projekte wählen, die hinein verschoben werden"},
	{actAdoptAll, areaContainers, "tick movable", "Tick every project of the table that can move", "bewegliche markieren|tick movable", "Jedes Projekt der Tabelle markieren, das verschoben werden kann"},
	{actAdoptRun, areaContainers, "move ticked", "Move the ticked projects after one question", "markierte verschieben|move ticked", "Die markierten Projekte nach einer Rückfrage verschieben"},
	{actServiceLog, areaRuns, "service log", "Open the log of the deploy service", "dienstlog|service log", "Das Log des Deploy-Dienstes öffnen"},
	{actLogLevel, areaRuns, "log level", "Choose the lowest level the service log shows", "log-stufe|log level", "Die niedrigste Stufe wählen, die das Dienstlog zeigt"},
	{actSaveLog, "", "save log", "Save the lines of the open log as a file", "log speichern|save log", "Die Zeilen des offenen Logs als Datei speichern"},
	{actDiagnose, areaRuns, "diagnose", "Write the diagnostic package from the service log", "diagnose", "Das Diagnosepaket aus dem Dienstlog schreiben"},
	{actMajor, areaDetail, "update to newest", "Update the stack once to the newest version", "auf neueste aktualisieren|update to newest", "Den Stack einmalig auf die neueste Version aktualisieren"},
	{actBackup, areaDetail, "backup settings", "Edit the backup rules of the stack", "backup-einstellungen|backup settings", "Die Backup-Regeln des Stacks bearbeiten"},
	{actCompose, areaDetail, "compose file", "Edit the compose file of the stack", "compose-datei|compose file", "Die Compose-Datei des Stacks bearbeiten"},
	{actCheckForm, areaDetail, "check settings", "Edit the checks of the stack", "prüfung einstellen|check settings", "Die Prüfung des Stacks bearbeiten"},
	{actStackRemove, "", "remove stack", "Remove the marked stack for good, with its data", "stack entfernen|remove stack", "Den markierten Stack endgültig mit seinen Daten entfernen"},
	{actRemoveSettings, areaDetail, "clear settings", "Remove all settings of the stack", "einstellungen entfernen|clear settings", "Alle Einstellungen des Stacks entfernen"},
	{actMoveUp, "", "move up", "Move the marked entry up", "nach oben|move up", "Den markierten Eintrag nach oben verschieben"},
	{actMoveDown, "", "move down", "Move the marked entry down", "nach unten|move down", "Den markierten Eintrag nach unten verschieben"},
	{actSetupDeploy, areaStacks, "set up deploy service", "Set up the deploy service where it does not exist yet", "deploy-dienst einrichten|set up deploy service", "Den Deploy-Dienst einrichten, wo es ihn noch nicht gibt"},
	{actApprove, areaProposals, "approve", "Approve the open proposal", "freigeben|approve", "Den geöffneten Vorschlag freigeben"},
	{actReject, areaProposals, "reject", "Reject the open proposal", "ablehnen|reject", "Den geöffneten Vorschlag ablehnen"},
	{actPair, areaHost, "pair|pair with host", "Pair this host with another host by a token", "koppeln|mit host koppeln|pair", "Diesen Host mit einem anderen Host per Token koppeln"},
	{actStationRekey, areaHost, "replace key", "Replace the key of this host as a control station on every coupled host", "schlüssel ersetzen|replace key", "Den Schlüssel dieses Hosts als Leitstelle auf jedem gekoppelten Host ersetzen"},
	{actInstance, areaDeployment, "instance", "Choose the deploy service whose settings are shown", "instanz|instance", "Den Deploy-Dienst wählen, dessen Einstellungen gezeigt werden"},
	{actHookAdd, areaDetail, "add hook", "Add a webhook for the stack", "hook anlegen|add hook", "Einen Webhook für den Stack anlegen"},
	{actCancelRun, "", "cancel run", "Cancel the run of the marked stack that is going", "lauf abbrechen|cancel run",
		"Den laufenden Lauf des markierten Stacks abbrechen"},
	{actHookRemove, areaDetail, "remove hook", "Remove a webhook of the stack", "hook entfernen|remove hook", "Einen Webhook des Stacks entfernen"},
	{actGrantAdd, areaDetail, "grant", "Grant an action on the stack to a user or a control station", "freigabe erteilen|grant", "Einem Benutzer oder einer Leitstelle eine Aktion auf dem Stack freigeben"},
	{actGrantRemove, areaDetail, "withdraw grant", "Withdraw a grant on the stack", "freigabe entziehen|withdraw grant", "Eine Freigabe auf dem Stack entziehen"},
	{actNetJoin, areaDetail, "join network", "Join a service of the stack to its proxy network", "netz beitreten|join network", "Einen Dienst des Stacks seinem Proxy-Netz beitreten lassen"},
	{actNetLeave, areaDetail, "end join", "End the join of the stack to its proxy network", "beitritt beenden|end join", "Den Beitritt des Stacks zu seinem Proxy-Netz beenden"},
	{actNetAdopt, areaDetail, "keep join", "Keep the join of the compose file as the file of Qatlas Host too", "beitritt übernehmen|keep join", "Den Beitritt der Compose-Datei auch als Datei von Qatlas Host halten"},
	{actMoveCheck, areaDetail, "move check", "Show what moving the stack to another host takes along and what stops it", "umzugsprüfung|move check", "Zeigen, was der Umzug des Stacks auf einen anderen Host mitnimmt und was ihn aufhält"},
	{actStatsPeriod, areaDetail, "resource period", "Change the period of the resource use shown", "auslastung zeitraum|resource period", "Den Zeitraum der gezeigten Auslastung wechseln"},
	{actStackExport, areaDetail, "export stack", "Write the stack into an encrypted archive file, to move it to another host", "stack exportieren|export stack", "Den Stack in eine verschlüsselte Archivdatei schreiben, um ihn auf einen anderen Host zu ziehen"},
	{actStackImport, areaStacks, "import stack", "Set up a stack from an encrypted archive of another host, after a preview", "stack importieren|import stack", "Einen Stack aus einem verschlüsselten Archiv eines anderen Hosts einrichten, nach einer Vorschau"},
	{actPromote, areaDetail, "take versions", "Take over the image versions of another stack", "versionen übernehmen|take versions", "Die Image-Versionen eines anderen Stacks übernehmen"},
	{actStackDetail, "", "stack detail", "Open the detail of the stack of the marked container or run", "stack-details|stack detail",
		"Die Details des Stacks des markierten Containers oder Laufs öffnen"},
	{actFiles, areaStacks, "files", "Open the files of the marked stack folder or of the stack", "dateien|files",
		"Die Dateien des markierten Stack-Ordners oder des Stacks öffnen"},
	{actFollow, areaStacks, "follow remote", "Follow the remote of the marked folder, keeping its local commits under a ref", "remote folgen|follow remote|follow",
		"Dem Remote des markierten Ordners folgen, seine lokalen Commits unter einem Ref sichern"},
	{actMerge, areaStacks, "merge remote", "Merge the remote into the local commits of the marked folder and push the merge", "remote mergen|merge remote|merge",
		"Den Remote in die lokalen Commits des markierten Ordners mergen und den Merge pushen"},
	{actChanges, areaStacks, "changes|diff", "Show the uncommitted changes of the marked stack or stack folder", "änderungen|changes|diff",
		"Die nicht committeten Änderungen des markierten Stacks oder Stack-Ordners zeigen"},
	{actCommit, areaStacks, "commit", "Commit the uncommitted changes of the stack folder, or of the ticked or marked stacks", "committen|commit",
		"Die nicht committeten Änderungen des Stack-Ordners oder der angehakten oder markierten Stacks committen"},
	{actTickReady, areaChanges, "tick ready", "Tick every change that is ready to commit", "bereite anhaken|tick ready",
		"Jede Änderung anhaken, die sich committen lässt"},
	{actAbort, areaStacks, "abort conflict", "Abort the merge or other operation left open in the stack folder", "konflikt abbrechen|abort conflict",
		"Den im Stack-Ordner offen gebliebenen Merge oder eine andere Operation abbrechen"},
	{actTakeMine, areaStacks, "take mine", "Resolve the marked conflict file of the open merge with the checked-out branch", "meins nehmen|take mine",
		"Die markierte Konfliktdatei des offenen Merge mit dem ausgecheckten Zweig lösen"},
	{actTakeTheirs, areaStacks, "take theirs", "Resolve the marked conflict file of the open merge with the merged branch", "ihres nehmen|take theirs",
		"Die markierte Konfliktdatei des offenen Merge mit dem gemergten Zweig lösen"},
	{actCommitMerge, areaStacks, "commit merge", "Commit the open merge once every file is resolved, and push it", "merge committen|commit merge",
		"Den offenen Merge committen, sobald jede Datei gelöst ist, und ihn pushen"},
	{actHeld, areaStacks, "held stacks", "Decide about the new stacks a limit holds back", "angehaltene stacks|held stacks", "Über die neuen Stacks entscheiden, die eine Grenze anhält"},
	{actAdmit, areaStacks, "admit ticked", "Let the ticked held back stacks start", "markierte zulassen|admit ticked", "Die markierten angehaltenen Stacks starten lassen"},
	{actAdmitAll, areaStacks, "admit all", "Let every held back stack of the source start", "alle zulassen|admit all", "Alle angehaltenen Stacks der Quelle starten lassen"},
	{actHistory, areaStacks, "history", "Show the latest commits of the stack folder", "verlauf|history",
		"Die letzten Commits des Stack-Ordners zeigen"},
	{actShowCommit, areaStacks, "commit diff", "Show the diff of the marked commit", "commit-diff|commit diff",
		"Den Diff des markierten Commits zeigen"},
	{actKnown, areaSecurity, "mark known", "Mark the marked finding or place as known", "als bekannt markieren|mark known",
		"Den markierten Fund oder Ort als bekannt markieren"},
	{actClear, areaSecurity, "clear suspicion", "Clear the marked suspicion of a break-in", "verdacht klären|clear suspicion", "Den markierten Einbruchsverdacht klären"},
	{actProgramCheck, areaSecurity, "compare programs", "Compare the program files with their packages now", "programme vergleichen|compare programs",
		"Die Programmdateien jetzt mit ihren Paketen vergleichen"},
	{actFileCheck, areaSecurity, "check system files", "Look for changed system files with AIDE now", "systemdateien prüfen|check system files",
		"Jetzt mit AIDE nach geänderten Systemdateien sehen"},
	{actUnban, areaSecurity, "lift ban", "Lift the ban of the marked blocked address", "sperre aufheben|lift ban", "Die Sperre der markierten gesperrten Adresse aufheben"},
	{actShowBans, areaSecurity, "show bans", "Show the addresses that fail2ban and CrowdSec block", "sperren zeigen|show bans", "Die Adressen zeigen, die fail2ban und CrowdSec sperren"},
	{actRights, areaSystem, "permissions", "Show the permissions of the marked entry", "rechte|permissions", "Die Rechte des markierten Eintrags zeigen"},
	{kittui.ActionTextNumbers, "", "line numbers", "Show or hide the line numbers of the text", "zeilennummern|line numbers", "Die Zeilennummern des Textes zeigen oder ausblenden"},
	{kittui.ActionTextReveal, "", "reveal", "Show or hide the masked values of the text", "aufdecken|reveal", "Die maskierten Werte des Textes zeigen oder verbergen"},
	{kittui.ActionLogFollow, "", "follow log", "Follow the end of the log as it grows", "log mitlesen|follow log", "Dem Ende des Logs folgen, während es wächst"},
	{kittui.ActionLogWrap, "", "wrap lines", "Wrap long lines of the log or cut them", "zeilen umbrechen|wrap lines", "Lange Zeilen des Logs umbrechen oder abschneiden"},
	{kittui.ActionLogTimestamps, "", "timestamps", "Show or hide the timestamps of the log", "zeitstempel|timestamps", "Die Zeitstempel des Logs zeigen oder ausblenden"},
	{kittui.ActionLogFilter, "", "log period", "Choose the period the log shows", "log-zeitraum|log period", "Den Zeitraum wählen, den das Log zeigt"},
}

func commandCatalog(row func(commandRow) (name, desc string)) map[kittui.TextID]string {
	c := map[kittui.TextID]string{}
	for _, r := range commandRows {
		c[commandText(r.id, "name")], c[commandText(r.id, "desc")] = row(r)
	}
	return c
}

func commandEnglish() map[kittui.TextID]string {
	c := commandCatalog(func(r commandRow) (string, string) { return r.en, r.enDesc })
	c[textCmdOpenArea], c[textCmdNotHere], c[textCmdArea] = "open %s first", "not available in this view", "Open the area %s"
	c[textCmdTab] = "Open the page %s of the area %s"
	c[textCmdSettings], c[textCmdSection] = "Open the settings", "Open the settings at %s"
	c[textCmdVault] = "vault"
	c[textCmdOpenDetail] = "open the detail of a stack first"
	return c
}

func commandGerman() map[kittui.TextID]string {
	c := commandCatalog(func(r commandRow) (string, string) { return r.de, r.deDesc })
	c[textCmdOpenArea], c[textCmdNotHere], c[textCmdArea] = "öffne zuerst %s", "in dieser Ansicht nicht verfügbar", "Den Bereich %s öffnen"
	c[textCmdTab] = "Die Seite %s des Bereichs %s öffnen"
	c[textCmdSettings], c[textCmdSection] = "Die Einstellungen öffnen", "Die Einstellungen bei %s öffnen"
	c[textCmdVault] = "tresor|vault"
	c[textCmdOpenDetail] = "öffne zuerst die Details eines Stacks"
	return c
}
