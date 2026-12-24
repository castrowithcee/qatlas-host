package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page that leads through the restore of a whole host.
const (
	textPageGuide        kittui.TextID = "page.bkwhole"
	textKeyGdNext        kittui.TextID = "key.gdnext"
	textKeyGdAgain       kittui.TextID = "key.gdagain"
	textKeyGdRead        kittui.TextID = "key.gdread"
	textKeyGdOpen        kittui.TextID = "key.gdopen"
	textKeyGdDiscard     kittui.TextID = "key.gddiscard"
	textKeyGdConfirm     kittui.TextID = "key.gdconfirm"
	textKeyGdBegin       kittui.TextID = "key.gdbegin"
	textKeyGdRetry       kittui.TextID = "key.gdretry"
	textKeyGdList        kittui.TextID = "key.gdlist"
	textKeyGdRun         kittui.TextID = "key.gdrun"
	textKeyGdSkip        kittui.TextID = "key.gdskip"
	textKeyGdNothing     kittui.TextID = "key.gdnothing"
	textKeyGdDone        kittui.TextID = "key.gddone"
	textKeyGdConnect     kittui.TextID = "key.gdconnect"
	textKeyGdConnectMore kittui.TextID = "key.gdconnectmore"
	textKeyGdCompare     kittui.TextID = "key.gdcompare"
	textKeyGdOldOff      kittui.TextID = "key.gdoldoff"
	textKeyGdDoctor      kittui.TextID = "key.gddoctor"
	textKeyGdSnaps       kittui.TextID = "key.gdsnaps"
	textKeyGdTake        kittui.TextID = "key.gdtake"
	textAnswerGdPlan     kittui.TextID = "gd.answerplan"
	textLeadGdPlan       kittui.TextID = "gd.leadplan"
	textColGdStep        kittui.TextID = "gd.colstep"
	textColGdState       kittui.TextID = "gd.colstate"
	textColGdNote        kittui.TextID = "gd.colnote"
	textColGdEntry       kittui.TextID = "gd.colentry"
	textColGdResult      kittui.TextID = "gd.colresult"
	textColGdKnow        kittui.TextID = "gd.colknow"
	textGdOpen           kittui.TextID = "gd.open"
	textGdRunning        kittui.TextID = "gd.running"
	textGdDone           kittui.TextID = "gd.done"
	textGdSkipped        kittui.TextID = "gd.skipped"
	textGdFailed         kittui.TextID = "gd.failed"
	textGdWaiting        kittui.TextID = "gd.waiting"
	textGdBack           kittui.TextID = "gd.back"
	textGdNoteOverdue    kittui.TextID = "gd.noteoverdue"
	textGdNoteWaiting    kittui.TextID = "gd.notewaiting"
	textGdNoteBack       kittui.TextID = "gd.noteback"
	textGdNoteTarget     kittui.TextID = "gd.notetarget"
	textGdNoteCut        kittui.TextID = "gd.notecut"
	textGdNoteMissed     kittui.TextID = "gd.notemissed"
	textGdNoteApplied    kittui.TextID = "gd.noteapplied"
	textGdNoteNothing    kittui.TextID = "gd.notenothing"
	textGdReading        kittui.TextID = "gd.reading"
	textGdCommandSays    kittui.TextID = "gd.commandsays"
	textGdIntro          kittui.TextID = "gd.intro"
	textGdBegin          kittui.TextID = "gd.begin"
	textGdComplete       kittui.TextID = "gd.complete"
	textGdFrom           kittui.TextID = "gd.from"
	textGdUnread         kittui.TextID = "gd.unread"
	textGdUnreadThen     kittui.TextID = "gd.unreadthen"
	textGdUnusable       kittui.TextID = "gd.unusable"
	textGdUnusableThen   kittui.TextID = "gd.unusablethen"
	textGdHead           kittui.TextID = "gd.head"
	textGdMore           kittui.TextID = "gd.more"
	textGdNothing        kittui.TextID = "gd.nothing"
	textGdRuns           kittui.TextID = "gd.runs"
	textGdLoading        kittui.TextID = "gd.loading"
	textGdOverdue        kittui.TextID = "gd.overdueline"
	textGdWaits          kittui.TextID = "gd.waits"
	textGdWaitsHow       kittui.TextID = "gd.waitshow"
	textGdTakenBack      kittui.TextID = "gd.takenback"
	textGdFailedWith     kittui.TextID = "gd.failedwith"
	textGdCutOff         kittui.TextID = "gd.cutoff"
	textGdUnknown        kittui.TextID = "gd.unknown"
	textGdTargetGone     kittui.TextID = "gd.targetgone"
	textGdLeftOut        kittui.TextID = "gd.leftout"
	textGdDoneMissed     kittui.TextID = "gd.donemissed"
	textGdDoneLine       kittui.TextID = "gd.doneline"
	textGdTargets        kittui.TextID = "gd.targets"
	textGdHosts          kittui.TextID = "gd.hosts"
	textGdService        kittui.TextID = "gd.service"
	textGdServiceLost    kittui.TextID = "gd.servicelost"
	textGdDoctorClean    kittui.TextID = "gd.doctorclean"
	textGdDoctorErrors   kittui.TextID = "gd.doctorerrors"
	textGdOldOn          kittui.TextID = "gd.oldon"
	textGdCompareAgain   kittui.TextID = "gd.compareagain"
	textGdBuilds         kittui.TextID = "gd.builds"
	textGdNoneTicked     kittui.TextID = "gd.noneticked"
	textGdNothingNew     kittui.TextID = "gd.nothingnew"
	textGdUnclear        kittui.TextID = "gd.unclear"
	textGdGroupHere      kittui.TextID = "gd.grouphere"
	textGdGroupNot       kittui.TextID = "gd.groupnot"
	textGdResApplied     kittui.TextID = "gd.resapplied"
	textGdResPresent     kittui.TextID = "gd.respresent"
	textGdResLeft        kittui.TextID = "gd.resleft"
	textGdResMissed      kittui.TextID = "gd.resmissed"
	textTitleGdDiscard   kittui.TextID = "title.gddiscard"
	textAskGdDiscard     kittui.TextID = "gd.askdiscard"
	textWhatGdDiscard    kittui.TextID = "gd.whatdiscard"
	textTitleGdRun       kittui.TextID = "title.gdrun"
	textAskGdRun         kittui.TextID = "gd.askrun"
	textWhatGdRun        kittui.TextID = "gd.whatrun"
	textWhatGdTimed      kittui.TextID = "gd.whattimed"
	textWhatGdQhost      kittui.TextID = "gd.whatqhost"
	textWhatGdStacks     kittui.TextID = "gd.whatstacks"
	textTitleGdVault     kittui.TextID = "title.gdvault"
	textLeadGdVault      kittui.TextID = "gd.leadvault"
	textFieldGdWay       kittui.TextID = "gd.fieldway"
	textHintGdWay        kittui.TextID = "gd.hintway"
	textGdByPassphrase   kittui.TextID = "gd.bypassphrase"
	textGdByRecovery     kittui.TextID = "gd.byrecovery"
	textFieldGdSecret    kittui.TextID = "gd.fieldsecret"
	textHintGdSecret     kittui.TextID = "gd.hintsecret"
	textGdMoreAdded      kittui.TextID = "gd.moreadded"
	textAskGdConfirm     kittui.TextID = "gd.askconfirm"
	textLeadGdTarget     kittui.TextID = "gd.leadtarget"
	textTitleGdStart     kittui.TextID = "title.gdstart"
	textAskGdStart       kittui.TextID = "gd.askstart"
	textWhatGdStart      kittui.TextID = "gd.whatstart"
	textTitleGdOldOff    kittui.TextID = "title.gdoldoff"
	textAskGdOldOff      kittui.TextID = "gd.askoldoff"
	textWhatGdOldOff     kittui.TextID = "gd.whatoldoff"
	textGdRebootThen     kittui.TextID = "gd.rebootthen"
)

func init() {
	for _, texts := range []map[kittui.TextID][2]string{guideTexts, guideStepTexts, guidePartTexts, guideKindTexts} {
		for id, p := range texts {
			backupRegularTexts[id] = p
		}
	}
}

var guideTexts = map[kittui.TextID][2]string{
	textPageGuide:        {"Restore a host", "Host wiederherstellen"},
	textKeyGdNext:        {"next step", "nächster Schritt"},
	textKeyGdAgain:       {"do it again", "noch einmal"},
	textKeyGdRead:        {"read the state", "Stand lesen"},
	textKeyGdOpen:        {"open step", "Schritt öffnen"},
	textKeyGdDiscard:     {"discard progress", "Fortschritt verwerfen"},
	textKeyGdConfirm:     {"confirm", "bestätigen"},
	textKeyGdBegin:       {"begin at the start", "von vorn beginnen"},
	textKeyGdRetry:       {"try again", "erneut versuchen"},
	textKeyGdList:        {"show entries", "Einträge zeigen"},
	textKeyGdRun:         {"restore ticked", "Angehaktes wiederherstellen"},
	textKeyGdSkip:        {"leave out", "auslassen"},
	textKeyGdNothing:     {"mark as done", "als erledigt merken"},
	textKeyGdDone:        {"mark as done", "als erledigt merken"},
	textKeyGdConnect:     {"connect target", "Ziel anbinden"},
	textKeyGdConnectMore: {"connect another", "weiteres anbinden"},
	textKeyGdCompare:     {"compare", "vergleichen"},
	textKeyGdOldOff:      {"it is off", "er ist aus"},
	textKeyGdDoctor:      {"run doctor", "Doctor starten"},
	textKeyGdSnaps:       {"read snapshots", "Stände lesen"},
	textKeyGdTake:        {"use snapshot", "Stand nehmen"},
	textAnswerGdPlan:     {"take this plan", "Plan übernehmen"},
	textLeadGdPlan: {
		"Tick what should come back. The later steps start from it, and nothing is restored yet. Parts that cannot work on this server are not in the list.",
		"Hake an, was zurückkommen soll. Die späteren Schritte gehen davon aus, und noch wird nichts wiederhergestellt. Teile, die auf diesem Server nicht wirken können, stehen nicht in der Liste.",
	},
	textColGdStep:     {"Step", "Schritt"},
	textColGdState:    {"State", "Zustand"},
	textColGdNote:     {"Result", "Ergebnis"},
	textColGdEntry:    {"Entry", "Eintrag"},
	textColGdResult:   {"Result", "Ergebnis"},
	textColGdKnow:     {"What to know", "Gut zu wissen"},
	textGdOpen:        {"open", "offen"},
	textGdRunning:     {"running", "läuft"},
	textGdDone:        {"done", "erledigt"},
	textGdSkipped:     {"left out", "ausgelassen"},
	textGdFailed:      {"failed", "gescheitert"},
	textGdWaiting:     {"waits", "wartet"},
	textGdBack:        {"taken back", "zurückgenommen"},
	textGdNoteOverdue: {"not confirmed in time", "nicht rechtzeitig bestätigt"},
	textGdNoteWaiting: {"confirm it until %s", "bis %s bestätigen"},
	textGdNoteBack:    {"nobody confirmed it", "nicht bestätigt"},
	textGdNoteTarget:  {"the target is not connected any more", "das Ziel ist nicht mehr angebunden"},
	textGdNoteCut:     {"cut off, run it again", "unterbrochen, erneut ausführen"},
	textGdNoteMissed:  {"%d to look at", "%d ansehen"},
	textGdNoteApplied: {"%d restored", "%d wiederhergestellt"},
	textGdNoteNothing: {"nothing was left to do", "es war nichts mehr zu tun"},
	textGdCommandSays: {"%s", "Meldung des Befehls: %s"},
	textGdReading:     {"Reading the state of the restore...", "Der Stand der Wiederherstellung wird gelesen..."},
	textGdIntro: {
		"Bring everything that fits from an old server back onto this one, step by step from its backup. You can stop at any time and go on later. Reading the state needs your sudo password.",
		"Hole Schritt für Schritt alles, was passt, aus dem Backup eines alten Servers auf diesen zurück. Du kannst jederzeit aufhören und später weitermachen. Zum Lesen des Stands braucht es dein sudo-Passwort.",
	},
	textGdBegin: {
		"Each step can be left out and done later. None of them locks another.",
		"Jeder Schritt lässt sich auslassen und später nachholen. Keiner sperrt einen anderen.",
	},
	textGdComplete:   {"The restore is complete. Every step is done or left out.", "Die Wiederherstellung ist fertig. Jeder Schritt ist erledigt oder ausgelassen."},
	textGdFrom:       {"From the snapshot %s of the target %s.", "Aus dem Stand %s des Ziels %s."},
	textGdUnread:     {"The state of the restore could not be read.", "Der Stand der Wiederherstellung ließ sich nicht lesen."},
	textGdUnreadThen: {"Nothing was changed. Try it again.", "Nichts wurde geändert. Versuche es erneut."},
	textGdUnusable:   {"The noted progress of the restore cannot be used.", "Der notierte Fortschritt der Wiederherstellung ist unbrauchbar."},
	textGdUnusableThen: {
		"Discard it and begin again. What is restored stays, and each step finds out what is left.",
		"Verwirf ihn und beginne neu. Was wiederhergestellt ist, bleibt, und jeder Schritt findet heraus, was noch fehlt.",
	},
	textGdHead:    {"Step %d of %d: %s", "Schritt %d von %d: %s"},
	textGdMore:    {"There is more to read here. Make the window higher.", "Hier steht noch mehr. Mach das Fenster höher."},
	textGdNothing: {"Nothing here yet.", "Hier ist noch nichts."},
	textGdRuns:    {"The step is running.", "Der Schritt läuft."},
	textGdLoading: {"Reading the snapshot. This can take a while...", "Der Stand wird gelesen. Das kann etwas dauern..."},
	textGdOverdue: {"The time to confirm is over. The change is being taken back.", "Die Zeit zum Bestätigen ist vorbei. Die Änderung wird zurückgenommen."},
	textGdWaits: {
		"The change stands, but it is taken back at %s unless a new login confirms it (%s).",
		"Die Änderung gilt, wird aber um %s zurückgenommen, wenn keine neue Anmeldung sie bestätigt (%s).",
	},
	textGdWaitsHow: {
		"Keep this session open. Log in again over SSH from a second terminal, start Qatlas Host there, open Backups > Restore a host and confirm this step.",
		"Lass diese Sitzung offen. Melde dich in einem zweiten Terminal neu über SSH an, starte dort Qatlas Host, öffne Backups > Host wiederherstellen und bestätige diesen Schritt.",
	},
	textGdTakenBack: {
		"The change was taken back, because no new login confirmed it in time. The server is as before this step.",
		"Die Änderung wurde zurückgenommen, weil keine neue Anmeldung sie rechtzeitig bestätigt hat. Der Server ist wie vor diesem Schritt.",
	},
	textGdFailedWith: {"The step failed: %s", "Der Schritt ist gescheitert: %s"},
	textGdCutOff:     {"The last run was cut off. The entries show what is left.", "Der letzte Lauf wurde unterbrochen. Die Einträge zeigen, was noch fehlt."},
	textGdUnknown: {
		"What became of the last change is not known any more. The entries show what is left.",
		"Was aus der letzten Änderung wurde, ist nicht mehr bekannt. Die Einträge zeigen, was noch fehlt.",
	},
	textGdTargetGone: {
		"The target %s of this restore is not connected any more. Connect it again under the same name.",
		"Das Ziel %s dieser Wiederherstellung ist nicht mehr angebunden. Binde es unter demselben Namen wieder an.",
	},
	textGdLeftOut: {"You left this step out. You can do it now.", "Du hast diesen Schritt ausgelassen. Du kannst ihn jetzt nachholen."},
	textGdDoneMissed: {
		"Done, but not everything you ticked came back (missing: %d). It stands first.",
		"Erledigt, aber nicht alles Angehakte kam zurück (es fehlen: %d). Es steht oben.",
	},
	textGdDoneLine: {"This step is done.", "Dieser Schritt ist erledigt."},
	textGdTargets:  {"Connected targets:", "Angebundene Ziele:"},
	textGdHosts: {
		"The repository holds snapshots of several hosts. Choose one of the old server.",
		"Im Repository liegen Stände mehrerer Hosts. Wähle einen des alten Servers.",
	},
	textGdService: {
		"The host service starts with the old state. Qatlas Host connects again on its own...",
		"Der Host-Dienst startet mit dem alten Zustand. Qatlas Host verbindet sich von selbst neu...",
	},
	textGdServiceLost: {
		"The host service does not answer yet. Look at it under Host > Services.",
		"Der Host-Dienst antwortet noch nicht. Sieh ihn dir unter Host > Dienste an.",
	},
	textGdDoctorClean:  {"The doctor found no error.", "Der Doctor hat keinen Fehler gefunden."},
	textGdDoctorErrors: {"The doctor found errors. Repair them, then run it again.", "Der Doctor hat Fehler gefunden. Behebe sie und starte ihn dann erneut."},
	textGdOldOn: {
		"You have not said yet that the old server is off (step 4). While it runs, both servers disturb each other here.",
		"Du hast noch nicht bestätigt, dass der alte Server aus ist (Schritt 4). Solange er läuft, stören sich beide Server hier.",
	},
	textGdCompareAgain: {"Compare again (step 3) to see possible conflicts here.", "Vergleiche erneut (Schritt 3), um mögliche Konflikte hier zu sehen."},
	textGdBuilds:       {"Better do these steps first:", "Mache besser zuerst diese Schritte:"},
	textGdNoneTicked:   {"Nothing is ticked, so the step is left out.", "Nichts ist angehakt, der Schritt wird also ausgelassen."},
	textGdNothingNew:   {"Nothing is left to restore here.", "Hier gibt es nichts mehr wiederherzustellen."},
	textGdUnclear: {
		"Your plan leaves these parts out, but no entry stands for them. Look at the entries yourself:",
		"Dein Plan lässt diese Teile aus, aber kein Eintrag steht für sie. Sieh die Einträge selbst durch:",
	},
	textGdGroupHere:    {"Here already, stays as it is", "Schon hier, bleibt unverändert"},
	textGdGroupNot:     {"Not taken over", "Wird nicht übernommen"},
	textGdResApplied:   {"restored", "wiederhergestellt"},
	textGdResPresent:   {"was here", "war schon da"},
	textGdResLeft:      {"left out", "ausgelassen"},
	textGdResMissed:    {"not restored", "nicht zurück"},
	textTitleGdDiscard: {"Discard the progress", "Fortschritt verwerfen"},
	textAskGdDiscard:   {"Forget how far the restore of this server is?", "Vergessen, wie weit die Wiederherstellung dieses Servers ist?"},
	textWhatGdDiscard: {
		"What is restored stays. You choose the snapshot again, and each step finds out what is left.",
		"Was wiederhergestellt ist, bleibt. Du wählst den Stand neu, und jeder Schritt findet heraus, was noch fehlt.",
	},
	textTitleGdRun: {"Restore this step", "Schritt wiederherstellen"},
	textAskGdRun:   {"%s: restore the ticked entries (%d)?", "%s: die angehakten Einträge (%d) wiederherstellen?"},
	textWhatGdRun: {
		"What is here stays unless an entry says otherwise. A second run changes nothing twice.",
		"Was hier ist, bleibt, wenn ein Eintrag nichts anderes sagt. Ein zweiter Lauf ändert nichts doppelt.",
	},
	textWhatGdTimed: {
		"The change is taken back after 10 minutes unless you confirm it from a new SSH login. Open sessions stay open. Have a second terminal ready.",
		"Die Änderung wird nach 10 Minuten zurückgenommen, wenn du sie nicht aus einer neuen SSH-Anmeldung bestätigst. Offene Sitzungen bleiben offen. Halte ein zweites Terminal bereit.",
	},
	textWhatGdQhost: {
		"The host service stops, gets the old state and starts again. If anything fails, the present state is put back.",
		"Der Host-Dienst stoppt, bekommt den alten Zustand und startet neu. Schlägt etwas fehl, kommt der jetzige Zustand zurück.",
	},
	textWhatGdStacks: {
		"Folders, volumes and databases of the ticked stacks get the content of the snapshot, then the stacks start.",
		"Ordner, Volumes und Datenbanken der angehakten Stacks bekommen den Inhalt des Stands, dann starten die Stacks.",
	},
	textTitleGdVault: {"Open the vault of the old server", "Vault des alten Servers öffnen"},
	textLeadGdVault: {
		"The vault comes back locked with its old passphrase. Qatlas Host hands it to the command only and never keeps it.",
		"Der Vault kommt mit seiner alten Passphrase verschlossen zurück. Qatlas Host gibt sie nur an den Befehl weiter und behält sie nie.",
	},
	textFieldGdWay:     {"Open with", "Öffnen mit"},
	textHintGdWay:      {"the recovery key is the one you saved when the vault was made", "den Wiederherstellungsschlüssel hast du beim Anlegen des Vaults gesichert"},
	textGdByPassphrase: {"passphrase", "Passphrase"},
	textGdByRecovery:   {"recovery key", "Wiederherstellungsschlüssel"},
	textFieldGdSecret:  {"Passphrase or key", "Passphrase oder Schlüssel"},
	textHintGdSecret:   {"a wrong one changes nothing", "eine falsche Eingabe ändert nichts"},
	textGdMoreAdded:    {"and %d more that are left out by default", "und %d weitere, die sonst ausgelassen werden"},
	textAskGdConfirm:   {"Keep the change of the step %s for good?", "Die Änderung des Schritts %s endgültig behalten?"},
	textLeadGdTarget: {
		"Connect the repository of the old server. You need the key of its backups, which you saved when it was made.",
		"Binde das Repository des alten Servers an. Du brauchst den Schlüssel seiner Backups, den du beim Anlegen gesichert hast.",
	},
	textTitleGdStart: {"Use this snapshot", "Diesen Stand nehmen"},
	textAskGdStart:   {"Restore this server from the snapshot %s of %s (%s)?", "Diesen Server aus dem Stand %s von %s (%s) wiederherstellen?"},
	textWhatGdStart: {
		"Nothing is restored yet. Qatlas Host only notes the choice, and every step asks before it changes something.",
		"Noch wird nichts wiederhergestellt. Qatlas Host merkt sich nur die Wahl, und jeder Schritt fragt, bevor er etwas ändert.",
	},
	textTitleGdOldOff: {"Old server", "Alter Server"},
	textAskGdOldOff:   {"Is the old server switched off for good?", "Ist der alte Server endgültig ausgeschaltet?"},
	textWhatGdOldOff: {
		"Two servers with the same stacks, VPN keys and SSH keys disturb each other. Qatlas Host cannot check it and only notes your answer.",
		"Zwei Server mit denselben Stacks, VPN-Schlüsseln und SSH-Schlüsseln stören einander. Qatlas Host kann es nicht prüfen und merkt sich nur deine Antwort.",
	},
	textGdRebootThen: {
		"Afterwards log in again, start Qatlas Host and open Backups > Restore a host. The restore goes on there.",
		"Melde dich danach neu an, starte Qatlas Host und öffne Backups > Host wiederherstellen. Dort geht es weiter.",
	},
}
