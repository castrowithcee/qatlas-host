package tui

import (
	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// keyNote is the one-sentence explanation, English and German, of an own action of the key table. Standard
// actions of the kit bring theirs.
type keyNote struct {
	action kittui.ActionID
	en, de string
}

var keyNotes = []keyNote{
	{tuiparts.ActRemoveAll, "Removes every message.", "Entfernt alle Meldungen."},
	{actUp, "Moves the selection up.", "Bewegt die Auswahl nach oben."},
	{actDown, "Moves the selection down.", "Bewegt die Auswahl nach unten."},
	{actLeft, "Folds an entry of the sidebar or moves to the previous value.", "Klappt einen Eintrag der Seitenleiste zu oder wechselt zum vorigen Wert."},
	{actRight, "Unfolds an entry of the sidebar or moves to the next value.", "Klappt einen Eintrag der Seitenleiste auf oder wechselt zum nächsten Wert."},
	{actFirst, "Jumps to the first entry.", "Springt zum ersten Eintrag."},
	{actLast, "Jumps to the last entry.", "Springt zum letzten Eintrag."},
	{actPageUp, "Moves the selection up by a page.", "Bewegt die Auswahl um eine Seite nach oben."},
	{actPageDown, "Moves the selection down by a page.", "Bewegt die Auswahl um eine Seite nach unten."},
	{actEnter, "Opens or confirms the selected entry.", "Öffnet oder bestätigt den gewählten Eintrag."},
	{actMenu, "Opens the menu with all areas and their pages.", "Öffnet das Menü mit allen Bereichen und ihren Seiten."},
	{actNext, "Moves to the next field of the form.", "Wechselt zum nächsten Feld des Formulars."},
	{actPrev, "Moves to the previous field of the form.", "Wechselt zum vorigen Feld des Formulars."},
	{actToggle, "Ticks or unticks the selected entry.", "Setzt oder entfernt das Häkchen am gewählten Eintrag."},
	{actStackDetail, "Opens the detail of the stack this entry belongs to.", "Öffnet das Detail des Stacks, zu dem dieser Eintrag gehört."},
	{actWork, "Lists the work under way and how the last work ended.", "Listet die laufende Arbeit und wie die letzte Arbeit endete."},
	{actOutline, "Shows or hides the outline of the help topics.", "Zeigt oder verbirgt die Gliederung der Hilfethemen."},

	{actDeploy, "Rolls out the stack from its repository right away.", "Rollt den Stack sofort aus seinem Repository aus."},
	{actPause, "Stops the stack from being updated until you lift the pause.", "Hält den Stack von Updates ab, bis du die Pause aufhebst."},
	{actUnpause, "Lets the stack be updated again.", "Lässt den Stack wieder aktualisieren."},
	{actPin, "Keeps the stack on its current version.", "Hält den Stack auf seiner aktuellen Version."},
	{actUnpin, "Lets the stack move to newer versions again.", "Lässt den Stack wieder auf neuere Versionen wechseln."},
	{actResume, "Takes the stack back into regular updates after a failed one.", "Nimmt den Stack nach einem fehlgeschlagenen Update wieder in die regelmäßigen Updates auf."},
	{actUpdate, "Moves the stack to the newest versions its rules allow.", "Setzt den Stack auf die neuesten Versionen, die seine Regeln erlauben."},
	{actCheck, "Looks for newer images of the stack at the registries.", "Sucht in den Registries nach neueren Images des Stacks."},
	{actCheckAll, "Looks for newer images of all stacks of every engine at the registries.", "Sucht in den Registries nach neueren Images aller Stacks jeder Engine."},
	{actRollback, "Returns the stack to the state before its last update.", "Setzt den Stack auf den Stand vor seinem letzten Update zurück."},
	{actRestore, "Brings back the data of a backup of the stack.", "Stellt die Daten einer Sicherung des Stacks wieder her."},
	{actMajor, "Updates the stack once to the newest version, without changing its rules.", "Aktualisiert den Stack einmal auf die neueste Version, ohne seine Regeln zu ändern."},
	{actPromote, "Takes the versions of another stack over into this one.", "Übernimmt die Versionen eines anderen Stacks in diesen."},
	{actOpenPort, "Opens a port of the stack that the firewall blocks.", "Gibt einen Port des Stacks frei, den die Firewall sperrt."},
	{actDataDirs, "Creates the data directories the stack is missing.", "Legt die Datenverzeichnisse an, die dem Stack fehlen."},

	{actRebootList, "Lists the packages that ask for the restart of the host, one per line.", "Listet die Pakete, die den Neustart des Hosts verlangen, je eines pro Zeile."},
	{actHostReboot, "Restarts the whole host after you confirm. Every service and stack stops while it restarts.", "Startet den ganzen Host nach Ihrer Bestätigung neu. Alle Dienste und Stacks stoppen, während er neu startet."},
	{actServiceStart, "Starts the marked service now.", "Startet den markierten Dienst jetzt."},
	{actServiceStop, "Stops the marked service now.", "Stoppt den markierten Dienst jetzt."},
	{actServiceRestart, "Stops the marked service and starts it again.", "Stoppt den markierten Dienst und startet ihn neu."},
	{actServiceEnable, "Lets the marked service start at every boot.", "Lässt den markierten Dienst bei jedem Hochfahren starten."},
	{actServiceDisable, "Stops the marked service from starting at boot.", "Hält den markierten Dienst davon ab, beim Hochfahren zu starten."},
	{actUpdatesRefresh, "Asks the package sources which updates exist. Nothing is installed.", "Fragt die Paketquellen, welche Updates es gibt. Es wird nichts installiert."},
	{actUpdatesInstall, "Installs all available updates, after you confirm.", "Spielt alle verfügbaren Updates ein, nachdem du bestätigt hast."},
	{actKnown, "Marks the marked finding or the place of the marked login as known, after asking.", "Markiert den markierten Fund oder den Ort der markierten Anmeldung nach Rückfrage als bekannt."},
	{actClear, "Clears the marked suspicion of a break-in with a reason, after asking.", "Markiert den markierten Einbruchsverdacht mit einem Grund und nach Rückfrage als geklärt."},
	{actProgramCheck, "Compares the program files with their packages now, after asking.", "Vergleicht nach Rückfrage die Programmdateien jetzt mit ihren Paketen."},
	{actFileCheck, "Looks for changed system files with AIDE now, after asking.", "Sieht nach Rückfrage jetzt mit AIDE nach geänderten Systemdateien."},
	{actUnban, "Lifts the ban of the marked address as root, after you confirm. The question shows the exact command.", "Hebt die Sperre der markierten Adresse als root auf, nachdem du bestätigt hast. Die Rückfrage zeigt den genauen Befehl."},
	{actShowBans, "Opens the list of blocked addresses on Security > Firewall.", "Öffnet die Liste der gesperrten Adressen unter Sicherheit > Firewall."},
	{actSkip, "Leaves the step shown for later, in the first setup an optional one and in the restore of a host any of them. It can be done at any time.", "Lässt den gezeigten Schritt für später aus, in der Ersteinrichtung einen optionalen, beim Wiederherstellen eines Hosts jeden. Er lässt sich jederzeit nachholen."},
	{actFsFile, "Asks for a setup file, checks it against the host and shows what it would do. One confirmation runs it. The file is not stored.", "Fragt nach einer Einrichtungsdatei, prüft sie gegen den Host und zeigt, was sie tun würde. Eine Bestätigung führt sie aus. Die Datei wird nicht gespeichert."},
	{actFsProfile, "Offers the base and the roles that come with Qatlas Host, shows what they would do and runs it after one confirmation. Nothing is stored.", "Bietet die Grundlage und die Rollen an, die Qatlas Host mitbringt, zeigt, was sie tun würden, und führt sie nach einer Bestätigung aus. Es wird nichts gespeichert."},
	{actLogsNext, "Reads the next page of older entries of the system log.", "Liest die nächste Seite älterer Einträge des Systemprotokolls."},
	{actLogsPrev, "Reads the previous page of newer entries of the system log.", "Liest die vorige Seite neuerer Einträge des Systemprotokolls."},
	{actRecipeInstall, "Installs the marked tool from its recipe, after the form of its settings and your confirmation.", "Installiert das markierte Werkzeug aus seinem Rezept, nach dem Formular seiner Einstellungen und deiner Bestätigung."},
	{actRecipeTakeOver, "Hands the marked tool, which is here without Qatlas Host, to Qatlas Host without changing a package.", "Übergibt das markierte Werkzeug, das ohne Qatlas Host da ist, an Qatlas Host, ohne ein Paket zu ändern."},
	{actRecipeCorrect, "Brings the marked tool to what this release of Qatlas Host sets up, with its stored settings, after your confirmation.", "Bringt das markierte Werkzeug mit seinen gespeicherten Einstellungen auf den Stand dieses Release von Qatlas Host, nachdem du bestätigt hast."},
	{actUpdatesSecurity, "Installs only the security updates, after you confirm.", "Spielt nur die Sicherheitsupdates ein, nachdem du bestätigt hast."},
	{actStackStart, "Starts all containers of the stack.", "Startet alle Container des Stacks."},
	{actStackStop, "Stops all containers of the stack.", "Stoppt alle Container des Stacks."},
	{actStackRemove, "Removes the stack for good after you typed its name: containers, volumes, folder, data, secrets, routes and webhooks. Runs and the Git history stay.", "Entfernt den Stack endgültig, nachdem du seinen Namen getippt hast: Container, Volumes, Ordner, Daten, Secrets, Routen und Webhooks. Läufe und die Git-Historie bleiben."},
	{actCancelRun, "Ends the run of the stack that is going, and rolls the stack back if the run already changed it.", "Beendet den laufenden Lauf des Stacks und rollt den Stack zurück, falls der Lauf ihn schon verändert hat."},
	{actStackRestart, "Restarts all containers of the stack.", "Startet alle Container des Stacks neu."},
	{actContainerLogs, "Shows the output of the container, or of the whole stack.", "Zeigt die Ausgabe des Containers oder des ganzen Stacks."},

	{actServiceLog, "Shows the log of the deploy service.", "Zeigt das Log des Deploy-Dienstes."},
	{actLogLevel, "Chooses the lowest level the log shows.", "Wählt die niedrigste Stufe, die das Log zeigt."},
	{actSaveLog, "Saves the lines of the log as a file.", "Speichert die Zeilen des Logs als Datei."},
	{actDiagnose, "Writes a package with the data needed to find a fault.", "Schreibt ein Paket mit den Daten, die zur Fehlersuche nötig sind."},
	{kittui.ActionLogFollow, "Keeps the view on the newest line as new ones arrive.", "Hält die Ansicht auf der neuesten Zeile, wenn neue eintreffen."},
	{kittui.ActionLogNextMatch, "Jumps to the next match of the search.", "Springt zum nächsten Treffer der Suche."},
	{kittui.ActionLogPrevMatch, "Jumps to the previous match of the search.", "Springt zum vorigen Treffer der Suche."},
	{kittui.ActionLogWrap, "Wraps long lines or cuts them off.", "Bricht lange Zeilen um oder schneidet sie ab."},
	{kittui.ActionLogTimestamps, "Shows or hides the time column.", "Zeigt oder verbirgt die Zeitspalte."},
	{kittui.ActionLogFilter, "Limits the log to a period.", "Begrenzt das Log auf einen Zeitraum."},
	{kitview.ActionRepair, "Repairs the failed check, after asking.", "Behebt die fehlgeschlagene Prüfung, nach Rückfrage."},

	{actFiles, "Opens the files of the stack folder.", "Öffnet die Dateien des Stack-Ordners."},
	{actRemote, "Gives the folder a remote repository to roll out from.", "Gibt dem Ordner ein Remote-Repository, aus dem ausgerollt wird."},
	{actRekey, "Replaces the pinned host key of the git server after it changed.", "Ersetzt den angehefteten Hostschlüssel des Git-Servers, nachdem er sich geändert hat."},
	{actSecure, "Makes the folder safe to keep in a git repository.", "Macht den Ordner sicher für die Ablage in einem Git-Repository."},
	{actFollowHost, "Switches whether the instance follows the notification channels of the host or sends through its own.", "Schaltet um, ob die Instanz den Benachrichtigungskanälen des Hosts folgt oder über ihre eigenen sendet."},
	{actFollow, "Moves the branch to the remote when it has commits the remote lacks, and keeps them under a ref.", "Setzt den Zweig auf den Remote, wenn er Commits hat, die dem Remote fehlen, und sichert sie unter einem Ref."},
	{actMerge, "Merges the remote into the commits the remote lacks and pushes the merge, when they do not conflict.", "Mergt den Remote in die Commits, die ihm fehlen, und pusht den Merge, wenn sie nicht kollidieren."},
	{actChanges, "Shows the changed files that are not committed yet.", "Zeigt die geänderten Dateien, die noch nicht committet sind."},
	{actCommit, "Commits the changes of the folder, or of the ticked or marked stack, after asking.", "Committet die Änderungen des Ordners oder der angehakten oder markierten Stacks, nach Rückfrage."},
	{actTickReady, "Ticks every change that is ready to commit. The others stay unticked.", "Hakt jede Änderung an, die sich committen lässt. Die übrigen bleiben ohne Häkchen."},
	{actAbort, "Aborts the open merge or other operation, after asking.", "Bricht den offenen Merge oder eine andere Operation ab, nach Rückfrage."},
	{actTakeMine, "Settles the marked conflict file of an open merge with the checked-out branch, after asking.", "Löst die markierte Konfliktdatei eines offenen Merge mit dem ausgecheckten Zweig, nach Rückfrage."},
	{actTakeTheirs, "Settles the marked conflict file of an open merge with the merged branch, after asking.", "Löst die markierte Konfliktdatei eines offenen Merge mit dem gemergten Zweig, nach Rückfrage."},
	{actCommitMerge, "Commits the open merge once every file is settled and pushes it, after asking.", "Committet den offenen Merge, sobald jede Datei gelöst ist, und pusht ihn, nach Rückfrage."},
	{actHeld, "Lists the new stacks that a limit holds back, where you decide whether they start.", "Listet die neuen Stacks, die eine Grenze anhält. Dort entscheidest du, ob sie starten."},
	{actAdmit, "Lets the ticked stacks start once past the limit, after asking.", "Lässt die markierten Stacks nach einer Rückfrage einmalig trotz der Grenze starten."},
	{actAdmitAll, "Lets every held back stack of the source start once past the limit, after asking.", "Lässt alle angehaltenen Stacks der Quelle nach einer Rückfrage einmalig trotz der Grenze starten."},
	{actHistory, "Lists the earlier commits of the folder.", "Listet die früheren Commits des Ordners."},
	{actShowCommit, "Shows what the chosen commit changed.", "Zeigt, was der gewählte Commit geändert hat."},
	{kittui.ActionTextNumbers, "Shows or hides the line numbers.", "Zeigt oder verbirgt die Zeilennummern."},
	{kittui.ActionTextReveal, "Reveals or masks the hidden values.", "Deckt die verborgenen Werte auf oder maskiert sie."},

	{actBackupCheck, "Checks the marked backup target as root: its free space where it reports one, and that its repository opens with its key.", "Prüft das markierte Backup-Ziel als root: seinen freien Platz, wo es ihn meldet, und dass sich sein Repository mit seinem Schlüssel öffnen lässt."},
	{actBackupSnapshots, "Reads the snapshots of every host in the repository of the marked target as root, after the sudo password, and lists them on the page Regular backup to browse and restore.", "Liest die Stände aller Hosts im Repository des markierten Ziels als root, nach dem sudo-Passwort, und listet sie auf der Seite des regelmäßigen Backups zum Durchsuchen und Wiederherstellen."},
	{actBackupShowKey, "Shows the key of the backups of the marked target again, after the sudo password.", "Zeigt den Schlüssel der Backups des markierten Ziels erneut, nach dem sudo-Passwort."},
	{actBackupKeepKeys, "Encrypts the keys of all targets for the control stations that keep the backup keys of this host and lack a copy, after the sudo password.", "Verschlüsselt die Schlüssel aller Ziele für die Leitstellen, die die Backup-Schlüssel dieses Hosts verwahren und noch keine Kopie haben, nach dem sudo-Passwort."},
	{actBackupOn, "Chooses a target and switches the regular backup of the host on to it, after asking. Pressed again, it changes the target.", "Wählt ein Ziel und schaltet das regelmäßige Backup des Hosts darauf ein, nach einer Rückfrage. Nochmals gedrückt wechselt es das Ziel."},
	{actBackupOff, "Switches the regular backup of the host off, after asking. Targets, snapshots and settings stay.", "Schaltet das regelmäßige Backup des Hosts aus, nach einer Rückfrage. Ziele, Stände und Einstellungen bleiben."},
	{actBackupAdopt, "Takes over a backup with restic that was found and that Qatlas Host does not run: asks for its key, then Qatlas Host runs it as the regular backup and switches off what started it, after asking. Can be undone.", "Übernimmt ein gefundenes Backup mit restic, das Qatlas Host nicht führt: fragt nach seinem Schlüssel, dann führt Qatlas Host es als regelmäßiges Backup und schaltet ab, was es gestartet hat, nach einer Rückfrage. Lässt sich rückgängig machen."},
	{actBackupBrowse, "Lists the files of the marked snapshot as root, after the sudo password. They show in the terminal while the command runs. Nothing is changed.", "Listet die Dateien des markierten Stands als root auf, nach dem sudo-Passwort. Sie erscheinen im Terminal, während der Befehl läuft. Nichts wird verändert."},
	{actBackupRestore, "Brings a file or folder of the marked snapshot back, to its old place or below a folder, after asking. What is there is overwritten and not kept.", "Stellt eine Datei oder einen Ordner des markierten Stands wieder her, an den alten Ort oder unter einem Ordner, nach einer Rückfrage. Was dort liegt, wird überschrieben und nicht aufbewahrt."},
	{actBackupRestoreStack, "Brings a stack back from the marked snapshot, after asking: stops it, replaces its data folders and volumes, loads the dumps of its databases and starts it again. Its data now is not kept.", "Stellt einen Stack aus dem markierten Stand wieder her, nach einer Rückfrage: stoppt ihn, ersetzt seine Datenordner und Volumes, spielt die Dumps seiner Datenbanken ein und startet ihn wieder. Seine jetzigen Daten werden nicht aufbewahrt."},
	{actGuideNext, "Goes on with the next step of the restore of a host. A step that failed or waits for its confirmation holds back no other.", "Geht zum nächsten Schritt der Wiederherstellung eines Hosts. Ein Schritt, der gescheitert ist oder auf seine Bestätigung wartet, hält keinen anderen auf."},
	{actGuideAgain, "Reads the entries of a step that is done again, so that you can restore more of them. What is here already is not done twice.", "Liest die Einträge eines erledigten Schritts neu, damit du weitere davon wiederherstellen kannst. Was schon hier ist, geschieht nicht doppelt."},
	{actBackupCompare, "Compares the marked snapshot with this server as root, after the sudo password: what fits, where problems are possible and what a restore does with each part. Nothing is changed or restored.", "Vergleicht den markierten Stand als root mit diesem Server, nach dem sudo-Passwort: was passt, wo Probleme möglich sind und was eine Wiederherstellung mit jedem Teil tut. Nichts wird verändert oder wiederhergestellt."},
	{actBackupExport, "Writes the marked snapshot, or a path of it, as a tar or zip file on this host, after asking. The file is new, owned by you with the mode 0600, and holds the secrets of the host in plain.", "Schreibt den markierten Stand oder einen Pfad daraus als tar- oder zip-Datei auf diesen Host, nach einer Rückfrage. Die Datei ist neu, gehört dir mit den Rechten 0600 und enthält die Geheimnisse des Hosts im Klartext."},
	{actBackupImport, "Restores files, folders or a stack from a tar or zip file on this host: checks the file, shows what it holds, then asks. What is overwritten is not kept.", "Stellt Dateien, Ordner oder einen Stack aus einer tar- oder zip-Datei auf diesem Host wieder her: prüft die Datei, zeigt ihren Inhalt und fragt dann. Was überschrieben wird, bleibt nicht erhalten."},
	{actBackupNow, "Starts a backup now, out of the schedule, after asking. It runs in the background.", "Startet jetzt ein Backup, außer der Reihe, nach einer Rückfrage. Es läuft im Hintergrund."},
	{actStorageClean, "Deletes the data every store has kept longer than its retention and gives the space back, after asking.", "Löscht die Daten, die ein Speicher länger als seine Aufbewahrung hält, und gibt den Platz zurück, nach Rückfrage."},
	{actFetch, "Reads the repository of the stack, or on the Profiles page the profile source, again right away.", "Liest das Repository des Stacks, auf der Seite Profile die Profilquelle, sofort neu ein."},
	{actProfileSource, "Sets the Git repository that profiles are taken from, or replaces it. A Git server first shows its host key to confirm. Needs root.", "Richtet das Git-Repository ein, aus dem Profile übernommen werden, oder ersetzt es. Ein Git-Server zeigt zuerst seinen Host-Schlüssel zur Bestätigung. Braucht root."},
	{actProfileSourceRemove, "Ends the profile source and deletes its deploy key and its copy. The repository and the profiles of the layers stay. Needs root.", "Beendet die Profilquelle und löscht ihren Deploy-Schlüssel und ihre Kopie. Das Repository und die Profile der Ebenen bleiben. Braucht root."},
	{actProfileTake, "Shows the difference between a file of the profile source and the profile of a layer, then gives the layer exactly that file at that commit, after asking.", "Zeigt den Unterschied zwischen einer Datei der Profilquelle und dem Profil einer Ebene und gibt der Ebene dann genau diese Datei in diesem Commit, nach Rückfrage."},
	{actProfileExport, "Prints this host as a profile without secrets and can save it to a file. Changes nothing on the host. Needs root.", "Gibt diesen Host als Profil ohne Geheimnisse aus und kann es in einer Datei speichern. Ändert nichts am Host. Braucht root."},
	{actProfileCompare, "Compares the assigned profiles with the host as root, so that the administrator, SSH and the firewall are read too. Changes nothing. Needs root.", "Vergleicht die zugewiesenen Profile als root mit dem Host, damit auch Administrator, SSH und Firewall gelesen werden. Ändert nichts. Braucht root."},
	{actTest, "Sends a test message through the chosen channel.", "Sendet eine Testnachricht über den gewählten Kanal."},
	{actPair, "Pairs this host with another one: the token that host made is pasted and traded for a permanent key.", "Koppelt diesen Host mit einem anderen: Das Token jenes Hosts wird eingefügt und gegen einen dauerhaften Schlüssel getauscht."},
	{actStationRekey, "Replaces the key this host uses as a control station on every coupled host, without pairing again.", "Ersetzt den Schlüssel, mit dem dieser Host als Leitstelle auftritt, auf jedem gekoppelten Host, ohne neu zu koppeln."},
	{actStationAccess, "Switches whether the deploy service of a rootless instance of a user who is no administrator answers control stations about its stacks, after you confirm and the sudo password.", "Schaltet um, ob der Deploy-Dienst einer rootless Instanz eines Benutzers ohne Admin-Recht Leitstellen über seine Stacks antwortet, nach deiner Bestätigung und dem sudo-Passwort."},
	{actInstance, "Chooses the deploy service these settings belong to.", "Wählt den Deploy-Dienst, zu dem diese Einstellungen gehören."},
	{actBackup, "Opens the backup settings of the stack.", "Öffnet die Sicherungseinstellungen des Stacks."},
	{actCompose, "Opens the compose file settings of the stack.", "Öffnet die Compose-Einstellungen des Stacks."},
	{actCheckForm, "Opens the checks that decide whether the stack runs well.", "Öffnet die Prüfungen, die entscheiden, ob der Stack gut läuft."},
	{actCheckProbe, "Asks the container of the stack once for the chosen suggested check and shows only the status and whether the texts were found.", "Fragt den Container des Stacks einmal mit der gewählten vorgeschlagenen Prüfung ab und zeigt nur den Status und ob die Texte gefunden wurden."},
	{actRemoveSettings, "Removes all settings of the stack after asking.", "Entfernt alle Einstellungen des Stacks, nach Rückfrage."},
	{actVault, "Sets up the vault that encrypts the credentials of the host, opens a locked one or changes it.", "Richtet den Tresor ein, der die Zugangsdaten des Hosts verschlüsselt, öffnet einen gesperrten oder ändert ihn."},
	{actACL, "Gives one more user or group rights to the folder, changes them or removes them.", "Gibt einem weiteren Benutzer oder einer Gruppe Rechte am Ordner, ändert sie oder entfernt sie."},
	{actHookAdd, "Adds a command that runs at a step of the stack's update.", "Fügt einen Befehl hinzu, der bei einem Schritt des Stack-Updates läuft."},
	{actHookRemove, "Removes the chosen command.", "Entfernt den gewählten Befehl."},
	{actGrantAdd, "Allows a user or a control station to run an action on the stack.", "Erlaubt einem Benutzer oder einer Leitstelle, eine Aktion auf dem Stack auszuführen."},
	{actGrantRemove, "Withdraws the permission of a user.", "Nimmt die Erlaubnis eines Benutzers zurück."},
	{actNetJoin, "Lets a service of the stack join its network with the reverse proxy, after asking.", "Lässt einen Dienst des Stacks seinem Netz mit dem Reverse-Proxy beitreten, nach Rückfrage."},
	{actNetLeave, "Ends the join at once and disconnects the running containers from the network, after asking.", "Beendet den Beitritt sofort und trennt die laufenden Container vom Netz, nach Rückfrage."},
	{actNetAdopt, "Keeps a join of the compose file as the file of Qatlas Host as well, after asking.", "Hält einen Beitritt der Compose-Datei zusätzlich als Datei von Qatlas Host, nach Rückfrage."},
	{actAdoptMulti, "Asks for the source and shows every foreign project with whether it can move there, and what to change where it cannot. It only reads.", "Fragt nach der Quelle und zeigt jedes fremde Projekt damit, ob es dorthin verschoben werden kann und was zu ändern ist, wo nicht. Das liest nur."},
	{actAdoptAll, "Ticks every project of the table that can move. A project that cannot move stays unticked.", "Markiert jedes Projekt der Tabelle, das verschoben werden kann. Ein Projekt, das nicht verschoben werden kann, bleibt unmarkiert."},
	{actAdoptRun, "Asks once about the ticked projects, with target, downtime and left-out files of each, then moves them one after the other.", "Fragt einmal nach den markierten Projekten, mit Ziel, Ausfallzeit und ausgelassenen Dateien je Projekt, und verschiebt sie dann nacheinander."},
	{actMoveCheck, "Shows what moving the stack to another host takes along and what stops it. It only reads.", "Zeigt, was der Umzug des Stacks auf einen anderen Host mitnimmt und was ihn aufhält. Das liest nur."},
	{actStackExport, "Writes the stack into one new encrypted file, to move it to another host: asks for the file, checks the stack, shows a passphrase once and asks for its last group, then asks again. The stack stops unless you keep it running.", "Schreibt den Stack in eine neue verschlüsselte Datei, um ihn auf einen anderen Host zu ziehen: fragt nach der Datei, prüft den Stack, zeigt einmal eine Passphrase und fragt nach ihrer letzten Gruppe, dann fragt es nochmals. Der Stack wird angehalten, wenn du ihn nicht weiterlaufen lässt."},
	{actStatsPeriod, "Changes the period shown: live, 1 hour, 24 hours or 7 days of the host load, 24 hours to 90 days of a stack. It only reads.", "Wechselt den Zeitraum: live, 1 Stunde, 24 Stunden oder 7 Tage bei der Auslastung des Hosts, 24 Stunden bis 90 Tage bei einem Stack. Das liest nur."},
	{actStackImport, "Sets up a stack from the encrypted archive of an export on another host: asks for the file, its passphrase and the new folder, reads the archive and shows a preview of what the stack may do on this host, then asks again. It also works on an empty page.", "Richtet einen Stack aus dem verschlüsselten Archiv eines Exports auf einem anderen Host ein: fragt nach der Datei, ihrer Passphrase und dem neuen Ordner, liest das Archiv und zeigt eine Vorschau, was der Stack auf diesem Host darf, dann fragt es nochmals. Es geht auch auf einer leeren Seite."},
	{actMoveUp, "Moves the chosen entry one place up.", "Verschiebt den gewählten Eintrag um eine Stelle nach oben."},
	{actMoveDown, "Moves the chosen entry one place down.", "Verschiebt den gewählten Eintrag um eine Stelle nach unten."},
	{actSetupDeploy, "Sets up the deploy service that rolls out the stacks.", "Richtet den Deploy-Dienst ein, der die Stacks ausrollt."},

	{actAssessFix, "Applies the fix of the marked finding as root, after you confirm. The question shows the exact command.", "Wendet die Behebung des markierten Befunds als root an, nachdem du bestätigt hast. Die Rückfrage zeigt den genauen Befehl."},
	{actVPNJoin, "Joins the hub of your own VPN with the invitation you paste, after asking. This host makes its own key and then shows an answer for the hub.", "Tritt der Zentrale deines eigenen VPN mit der eingefügten Einladung bei, nach Rückfrage. Dieser Host erzeugt seinen eigenen Schlüssel und zeigt danach eine Antwort für die Zentrale."},
	{actVPNAccept, "Lets a new host in with the answer you paste, after asking. The host becomes a member of your VPN.", "Lässt einen neuen Host mit der eingefügten Antwort herein, nach Rückfrage. Der Host wird Teilnehmer deines VPN."},
	{actVPNDevice, "Adds a device of yours, such as a phone, to your VPN after asking. Qatlas Host makes the key and shows the configuration once as a QR code, or you paste the public key the app of the device made.", "Fügt nach Rückfrage ein Gerät von dir, zum Beispiel ein Handy, zu deinem VPN hinzu. Qatlas Host erzeugt den Schlüssel und zeigt die Konfiguration einmal als QR-Code, oder du fügst den öffentlichen Schlüssel ein, den die App des Geräts erzeugt hat."},
	{actSSHVPN, "On a host in your VPN, closes SSH to the outside so that only your VPN reaches it, or opens it to everyone again, after asking. Closing is taken back after 10 minutes unless a new login through the VPN confirms it.", "Schließt auf einem Host in deinem VPN SSH nach außen, sodass nur dein VPN es erreicht, oder öffnet es nach Rückfrage wieder für alle. Das Schließen wird nach 10 Minuten zurückgenommen, wenn es keine neue Anmeldung über das VPN bestätigt."},
	{actVPNTakeOver, "Takes over a WireGuard that is on this host already, after asking. Qatlas Host then leads it with its key, address, port and peers. The old service stops and the VPN is down for a moment.", "Übernimmt ein WireGuard, das schon auf diesem Host läuft, nach Rückfrage. Qatlas Host führt es dann mit Schlüssel, Adresse, Port und Gegenstellen, der alte Dienst stoppt und das VPN ist kurz unterbrochen."},
	{actVPNMove, "Writes a moving package of this hub into a new file that a password of your choice encrypts, after asking, so that another host can take over as the hub without any member or device changing. The package holds the private key of the hub: keep it and the password apart.", "Schreibt nach Rückfrage ein Umzugspaket dieser Zentrale in eine neue Datei, die ein Passwort deiner Wahl verschlüsselt, damit ein anderer Host die Zentrale übernehmen kann, ohne dass sich ein Teilnehmer oder Gerät ändert. Das Paket enthält den privaten Schlüssel der Zentrale: Bewahre es und das Passwort getrennt auf."},
	{actVPNImport, "Makes this host the hub from a moving package and its password, after asking, with the key and members of the old hub, so that no member or device changes.", "Macht diesen Host nach Rückfrage aus einem Umzugspaket und seinem Passwort zur Zentrale, mit dem Schlüssel und den Teilnehmern der alten Zentrale, damit sich kein Teilnehmer oder Gerät ändert."},
	{actVPNDNS, "Looks up the DNS name of the hub and says whether it points to this host, so you know when the old hub can be removed. It changes nothing.", "Schlägt den DNS-Namen der Zentrale nach und sagt, ob er auf diesen Host zeigt, damit du weißt, wann die alte Zentrale entfernt werden kann. Es ändert nichts."},
	{actVPNMemberRemove, "Removes a member or a device of your VPN or takes back an open invitation, after asking.", "Entfernt einen Teilnehmer oder ein Gerät deines VPN oder zieht eine offene Einladung zurück, nach Rückfrage."},
	{actAssessAccept, "Marks the finding as accepted on purpose, with a reason you write. It stays listed and no longer counts for the score.", "Markiert den Befund bewusst als akzeptiert, mit einem Grund, den du schreibst. Er bleibt aufgelistet und zählt nicht mehr für die Punktzahl."},
	{actApprove, "Accepts the proposal so it is carried out.", "Nimmt den Vorschlag an, damit er ausgeführt wird."},
	{actReject, "Turns the proposal down.", "Lehnt den Vorschlag ab."},

	{actYes, "Confirms the question.", "Bestätigt die Frage."},
	{actNo, "Declines the question.", "Lehnt die Frage ab."},
	{actWithRemote, "Adds the folder together with the repository at an address, or clones a repository into a missing or empty folder.", "Fügt den Ordner zusammen mit dem Repository unter einer Adresse hinzu oder klont ein Repository in einen fehlenden oder leeren Ordner."},
	{actChoose, "Lets you pick which files of the folder to include.", "Lässt dich wählen, welche Dateien des Ordners aufgenommen werden."},
	{actRollbackData, "Returns the data of the stack as well as its version.", "Setzt neben der Version auch die Daten des Stacks zurück."},
	{actRollbackKeep, "Returns the version only and keeps the data as it is.", "Setzt nur die Version zurück und lässt die Daten, wie sie sind."},
	{actNotesCollapse, "Folds the release notes of every version in the detail.", "Klappt die Release-Notes aller Versionen in den Details ein."},
	{actNotesExpand, "Unfolds the release notes of every version in the detail.", "Klappt die Release-Notes aller Versionen in den Details aus."},
	{actRootless, "Sets the service up for a rootless engine.", "Richtet den Dienst für eine rootless Engine ein."},
	{actInstallAnyway, "Installs although a newer release of Qatlas Host is out.", "Installiert, obwohl es ein neueres Release von Qatlas Host gibt."},
	{actShowLog, "Shows the log of the runs just started.", "Zeigt das Log der eben gestarteten Läufe."},
	{actShowChanges, "Opens the uncommitted changes of the stack folder.", "Öffnet die nicht committeten Änderungen des Stack-Ordners."},
}

// The view of a control station explains its own actions.
func init() {
	for a, text := range controlview.Notes {
		keyNotes = append(keyNotes, keyNote{a, text[0], text[1]})
	}
	for _, n := range controlview.SharedNotes {
		labelNotes = append(labelNotes, labelNote{n.Action, n.Label, n.Text[0], n.Text[1]})
	}
}

// labelNote is the sentence of an action under one label of a hint.
type labelNote struct {
	action kittui.ActionID
	label  kittui.TextID
	en, de string
}

// labelNotes are the sentences of an action that does something else on a screen than its own sentence says,
// by the label its hint carries there.
var labelNotes = []labelNote{
	{actNext, textKeyZone, "Moves the focus to the next part of the screen.", "Setzt den Fokus auf den nächsten Teil des Bildschirms."},
	{actPrev, textKeyZone, "Moves the focus to the previous part of the screen.", "Setzt den Fokus auf den vorigen Teil des Bildschirms."},
	{actNext, kittui.TextKeyComplete, "Completes the path typed in the field.", "Ergänzt den im Feld getippten Pfad."},
	{actStackOnly, textKeyPropFilter, "Narrows the list to an area or a sender.", "Grenzt die Liste auf einen Bereich oder Absender ein."},
	{actEnter, textKeyDetails, "Opens the details of the marked entry.", "Öffnet die Details des markierten Eintrags."},
	{actEnter, textKeyLog, "Opens the log of the marked run.", "Öffnet das Log des markierten Laufs."},
	{actEnter, textKeyChgFiles, "Shows or hides the changed files of the marked entry.", "Zeigt oder verbirgt die geänderten Dateien des markierten Eintrags."},
	{actChanges, textKeyChgFolder, "Opens the changes of the folder, to discard one or settle a conflict.", "Öffnet die Änderungen des Ordners, um eine zu verwerfen oder einen Konflikt zu lösen."},
	{actEnter, textKeyDiff, "Shows what changed in the marked file.", "Zeigt, was sich an der markierten Datei geändert hat."},
	{actEnter, textOvKeyOpen, "Opens the marked entry.", "Öffnet den markierten Eintrag."},
	{actEnter, textKeyPick, "Takes the marked entry.", "Übernimmt den markierten Eintrag."},
	{actEnter, kittui.TextSectionsFold, "Folds or unfolds the release notes of the marked version.", "Klappt die Release-Notes der markierten Version ein oder aus."},
	{actEnter, textFilterKeep, "Keeps the filter and goes back to the list.", "Behält den Filter und kehrt zur Liste zurück."},
	{actEnter, kittui.TextKeyNext, "Moves on to the next field of the form.", "Wechselt zum nächsten Feld des Formulars."},
	{actEnter, kittui.TextKeyChoose, "Opens the choices of the field, or takes the marked entry.", "Öffnet die Auswahl des Feldes oder übernimmt den markierten Eintrag."},
	{actToggle, kittui.TextKeyChoose, "Opens the choices of the field.", "Öffnet die Auswahl des Feldes."},
	{actEnter, kittui.TextKeyEdit, "Edits the value of the field.", "Ändert den Wert des Feldes."},
	{actEnter, kittui.TextKeyCalendar, "Opens the calendar to pick a date.", "Öffnet den Kalender, um ein Datum zu wählen."},
	{actEnter, kittui.TextKeyNewLine, "Starts a new line in the field.", "Beginnt eine neue Zeile im Feld."},
	{actEnter, textKeyEdit, "Moves the focus into the form to edit it.", "Setzt den Fokus ins Formular, um es zu ändern."},
	{actToggle, textKeyExpand, "Shows the whole content of the proposal instead of its differences.", "Zeigt den ganzen Inhalt des Vorschlags statt seiner Unterschiede."},
	{actToggle, textKeyCollapse, "Shows the differences of the proposal instead of its whole content.", "Zeigt die Unterschiede des Vorschlags statt seines ganzen Inhalts."},
	{actNext, textKeyOfferNext, "Marks the next change of the profile and shows it.", "Markiert die nächste Änderung des Profils und zeigt sie."},
	{actChoose, textAnswerOfferProfiles, "Opens Settings > Profiles, where the rest of the differences stands.", "Öffnet Einstellungen > Profile, wo die übrigen Abweichungen stehen."},
	{actRemove, textKeyAsWithdraw, "Withdraws the acceptance of the marked finding, so that it counts again, after asking.", "Nimmt die Akzeptanz des markierten Befunds zurück, damit er wieder zählt, nach Rückfrage."},
	{actEdit, textKeyRaise, "Opens the limits, where a higher one lets the held back stacks start after asking.", "Öffnet die Grenzen. Eine höhere lässt die angehaltenen Stacks nach einer Rückfrage starten."},
	{actEdit, textKeyLimits, "Changes the limits of the deploy service for new stacks, after asking.", "Ändert die Grenzen des Deploy-Dienstes für neue Stacks, nach einer Rückfrage."},
	{actEdit, textKeyEditConflict, "Edits the marked conflict file in the editor, then settles it with the result, after asking.", "Bearbeitet die markierte Konfliktdatei im Editor und löst sie dann mit dem Ergebnis, nach Rückfrage."},
}

// The subsections of "This screen" in the Stacks list, one per element the keys act on, and the sentence of the
// tick on a folder row.
const (
	sectionFolderRow  kittui.TextID = "keysection.folder"
	sectionStackRow   kittui.TextID = "keysection.stack"
	sectionTicked     kittui.TextID = "keysection.ticked"
	sectionNetwork    kittui.TextID = "keysection.network"
	explainTickFolder kittui.TextID = "explain.toggle.folder"

	explainAnswer        kittui.TextID = "explain.enter.answer"
	explainOpenStack     kittui.TextID = "explain.enter.stack"
	explainOpenFolder    kittui.TextID = "explain.enter.folder"
	explainOpenContainer kittui.TextID = "explain.enter.container"
	explainOpenProposal  kittui.TextID = "explain.enter.proposal"
)

var overviewTexts = map[kittui.TextID][2]string{
	sectionFolderRow:     {"Folder row", "Ordnerzeile"},
	sectionStackRow:      {"Stack row", "Stackzeile"},
	sectionTicked:        {"Ticked stacks", "Angehakte Stacks"},
	sectionNetwork:       {"Network", "Netz"},
	explainAnswer:        {"Gives the preselected answer of the question.", "Gibt die vorgewählte Antwort auf die Frage."},
	explainOpenStack:     {"Opens the stack.", "Öffnet den Stack."},
	explainOpenFolder:    {"Opens the folder.", "Öffnet den Ordner."},
	explainOpenContainer: {"Opens the container.", "Öffnet den Container."},
	explainOpenProposal:  {"Opens the proposal.", "Öffnet den Vorschlag."},
	explainTickFolder:    {"Ticks or unticks all stacks of the folder.", "Setzt oder entfernt das Häkchen an allen Stacks des Ordners."},
}

// explainID is the catalog text of the sentence of an action.
func explainID(a kittui.ActionID) kittui.TextID { return kittui.TextID("explain." + string(a)) }

// labelExplainID is the catalog text of the sentence of action a under a hint label, empty where it has none.
func labelExplainID(a kittui.ActionID, label kittui.TextID) kittui.TextID {
	for _, n := range labelNotes {
		if n.action == a && n.label == label {
			return kittui.TextID("explain." + string(a) + "." + string(label))
		}
	}
	return ""
}

// detailsExplain is the sentence of enter under a question and on the lists of the areas, which name their entries;
// empty for any other action or label, and for an area that keeps the general sentence of the label.
func (m *Model) detailsExplain(a kittui.ActionID, label, row kittui.TextID) kittui.TextID {
	if a != actEnter {
		return ""
	}
	if m.modal != nil {
		return explainAnswer
	}
	if label != textKeyDetails {
		return ""
	}
	switch m.area {
	case areaStacks:
		if row == sectionFolderRow {
			return explainOpenFolder
		}
		return explainOpenStack
	case areaContainers:
		return explainOpenContainer
	case areaProposals, areaInbox:
		return explainOpenProposal
	}
	return ""
}

// addKeyNotes sets Explain on the own actions of table; actions without a note keep theirs.
func addKeyNotes(table []kittui.Action) []kittui.Action {
	notes := make(map[kittui.ActionID]keyNote, len(keyNotes))
	for _, n := range keyNotes {
		notes[n.action] = n
	}
	for i, a := range table {
		if _, ok := notes[a.ID]; ok {
			table[i].Explain = explainID(a.ID)
		}
	}
	return table
}

// keyNoteTexts returns the sentences and the texts of the overview in one language.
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
	for _, n := range labelNotes {
		c[labelExplainID(n.action, n.label)] = pick(n.en, n.de)
	}
	for id, names := range overviewTexts {
		c[id] = pick(names[0], names[1])
	}
	return c
}
