package stationtui

import (
	"maps"
	"sync"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

const (
	textPageGeneral kittui.TextID = "page.general"

	textKeyHost       kittui.TextID = "key.managehost"
	textKeyPassphrase kittui.TextID = "key.passphrase"
	textKeyContinue   kittui.TextID = "key.continue"

	textColStart    kittui.TextID = "col.start"
	textStartAbsent kittui.TextID = "start.absent"
	textStartLocked kittui.TextID = "start.locked"
	textStartAdvice kittui.TextID = "start.advice"

	textTitleSetup      kittui.TextID = "title.stationsetup"
	textLeadSetup       kittui.TextID = "lead.stationsetup"
	textTitleUnlock     kittui.TextID = "title.stationunlock"
	textLeadUnlock      kittui.TextID = "lead.stationunlock"
	textTitleReset      kittui.TextID = "title.stationreset"
	textLeadReset       kittui.TextID = "lead.stationreset"
	textTitleChange     kittui.TextID = "title.stationpassphrase"
	textLeadChange      kittui.TextID = "lead.stationpassphrase"
	textFieldPassphrase kittui.TextID = "field.passphrase"
	textFieldCurrent    kittui.TextID = "field.current"
	textFieldNew        kittui.TextID = "field.new"
	textFieldRepeat     kittui.TextID = "field.repeat"
	textFieldRecovery   kittui.TextID = "field.recovery"
	textHintPassphrase  kittui.TextID = "hint.passphrase"
	textHintNew         kittui.TextID = "hint.new"
	textHintRepeat      kittui.TextID = "hint.repeat"
	textHintRecovery    kittui.TextID = "hint.recovery"

	textProblemEmpty      kittui.TextID = "problem.empty"
	textProblemDiffer     kittui.TextID = "problem.differ"
	textProblemPassphrase kittui.TextID = "problem.passphrase"
	textProblemRecovery   kittui.TextID = "problem.recovery"
	textProblemRemains    kittui.TextID = "problem.remains"
	textProblemVault      kittui.TextID = "problem.vault"

	textTitleRecovery     kittui.TextID = "title.stationrecovery"
	textRecoveryQuestion  kittui.TextID = "recovery.question"
	textRecoveryNote      kittui.TextID = "recovery.note"
	textRecoveryFirst     kittui.TextID = "recovery.first"
	textAnswerKept        kittui.TextID = "answer.kept"
	textPassphraseChanged kittui.TextID = "passphrase.changed"
	textLocked            kittui.TextID = "station.locked"
	textNoAnswer          kittui.TextID = "station.noanswer"
	textBusyOpen          kittui.TextID = "busy.open"
	textBusyChange        kittui.TextID = "busy.change"
	textBusyCommand       kittui.TextID = "busy.command"

	textKeyUpdate    kittui.TextID = "key.selfupdate"
	textTitleUpdate  kittui.TextID = "title.selfupdate"
	textAskUpdate    kittui.TextID = "ask.selfupdate"
	textWhatUpdate   kittui.TextID = "what.selfupdate"
	textAnswerUpdate kittui.TextID = "answer.selfupdate"
	textBusyUpdate   kittui.TextID = "busy.selfupdate"
	textUpdated      kittui.TextID = "selfupdate.done"
	textUpdateFailed kittui.TextID = "selfupdate.failed"

	textGeneralSaved      kittui.TextID = "general.saved"
	textGeneralCannotSave kittui.TextID = "general.cannotsave"
	textGeneralSaveFailed kittui.TextID = "general.savefailed"
	textTitleDiscard      kittui.TextID = "title.discard"
	textAskDiscard        kittui.TextID = "ask.discard"
	textWhatDiscard       kittui.TextID = "what.discard"
	textAnswerDiscard     kittui.TextID = "answer.discard"

	textCmdOpen       kittui.TextID = "cmd.open"
	textCmdLocked     kittui.TextID = "cmd.locked"
	textCmdPair       kittui.TextID = "cmd.pair"
	textCmdReload     kittui.TextID = "cmd.reload"
	textCmdRekey      kittui.TextID = "cmd.rekey"
	textCmdDevice     kittui.TextID = "cmd.device"
	textCmdPassphrase kittui.TextID = "cmd.passphrase"
	textCmdLock       kittui.TextID = "cmd.lock"
	textCmdMessages   kittui.TextID = "cmd.messages"
	textCmdHelp       kittui.TextID = "cmd.help"
	textCmdQuit       kittui.TextID = "cmd.quit"
	textCmdHost       kittui.TextID = "cmd.host"
)

var texts = map[kittui.TextID]tuiparts.Pair{
	textPageGeneral: {"General", "Allgemein"},

	textKeyHost:       {"manage this host", "diesen Host verwalten"},
	textKeyPassphrase: {"change passphrase", "Passphrase ändern"},
	textKeyContinue:   {"continue", "weiter"},

	tuiparts.TextTitleHostChange: {"Confirm the change", "Änderung bestätigen"},
	tuiparts.TextTitleHostResult: {"Result", "Ergebnis"},

	textColStart:    {"Choice", "Auswahl"},
	"start.setup":   {"Set up a control station for this user", "Leitstelle für diesen Nutzer anlegen"},
	"start.unlock":  {"Unlock the control station", "Leitstelle entsperren"},
	"start.reset":   {"Reset a forgotten passphrase", "Vergessene Passphrase zurücksetzen"},
	"start.host":    {"Manage this host with Qatlas Host", "Diesen Host mit Qatlas Host verwalten"},
	textStartAbsent: {"Qatlas Host does not manage this computer. A control station of your own shows and reaches your hosts from here.", "Qatlas Host verwaltet diesen Rechner nicht. Eine eigene Leitstelle zeigt und erreicht deine Hosts von hier aus."},
	textStartLocked: {"The control station is locked.", "Die Leitstelle ist gesperrt."},
	textStartAdvice: {
		"For several devices, one central control station on a server is the better choice. You open it from every device over SSH.",
		"Für mehrere Geräte ist eine zentrale Leitstelle auf einem Server die bessere Wahl. Du öffnest sie von jedem Gerät aus über SSH.",
	},

	textTitleSetup: {"Set up a control station", "Leitstelle einrichten"},
	textLeadSetup: {
		"Choose a passphrase. It opens the vault with the keys and hosts of this control station and is asked at every start. It is stored nowhere.",
		"Wähle eine Passphrase. Sie öffnet den Tresor mit den Schlüsseln und Hosts dieser Leitstelle und wird bei jedem Start gefragt. Sie wird nirgends gespeichert.",
	},
	textTitleUnlock:     {"Unlock the control station", "Leitstelle entsperren"},
	textLeadUnlock:      {"Enter the passphrase of your control station.", "Gib die Passphrase deiner Leitstelle ein."},
	textTitleReset:      {"Reset the passphrase", "Passphrase zurücksetzen"},
	textLeadReset:       {"The recovery key you kept opens the vault once more and sets a new passphrase.", "Der Wiederherstellungsschlüssel, den du aufbewahrt hast, öffnet den Tresor und setzt eine neue Passphrase."},
	textTitleChange:     {"Change the passphrase", "Passphrase ändern"},
	textLeadChange:      {"The new passphrase applies from the next unlock. The recovery key stays valid.", "Die neue Passphrase gilt ab dem nächsten Entsperren. Der Wiederherstellungsschlüssel bleibt gültig."},
	textFieldPassphrase: {"Passphrase", "Passphrase"},
	textFieldCurrent:    {"Current passphrase", "Bisherige Passphrase"},
	textFieldNew:        {"New passphrase", "Neue Passphrase"},
	textFieldRepeat:     {"Repeat the new passphrase", "Neue Passphrase wiederholen"},
	textFieldRecovery:   {"Recovery key", "Wiederherstellungsschlüssel"},
	textHintPassphrase:  {"The input is hidden.", "Die Eingabe bleibt verborgen."},
	textHintNew:         {"The input is hidden. A long one of several words is best.", "Die Eingabe bleibt verborgen. Am besten ist eine lange aus mehreren Wörtern."},
	textHintRepeat:      {"The same passphrase once more.", "Dieselbe Passphrase noch einmal."},
	textHintRecovery:    {"The key that was shown when the control station was set up.", "Der Schlüssel, der beim Einrichten der Leitstelle gezeigt wurde."},

	textProblemEmpty:      {"The field is empty.", "Das Feld ist leer."},
	textProblemDiffer:     {"The two passphrases differ.", "Die beiden Passphrasen unterscheiden sich."},
	textProblemPassphrase: {"This passphrase does not open the control station.", "Diese Passphrase öffnet die Leitstelle nicht."},
	textProblemRecovery:   {"This recovery key does not open the control station.", "Dieser Wiederherstellungsschlüssel öffnet die Leitstelle nicht."},
	textProblemRemains: {
		"The folder %s holds an earlier control station without its key file. Put the file back or move the folder away.",
		"Der Ordner %s enthält eine frühere Leitstelle ohne ihre Schlüsseldatei. Lege die Datei zurück oder verschiebe den Ordner.",
	},
	textProblemVault: {"The control station does not open: %s", "Die Leitstelle öffnet sich nicht: %s"},

	textTitleRecovery:    {"Recovery key", "Wiederherstellungsschlüssel"},
	textRecoveryQuestion: {"Keep this recovery key now, apart from this computer.", "Bewahre diesen Wiederherstellungsschlüssel jetzt auf, getrennt von diesem Rechner."},
	textRecoveryNote: {
		"It is one key, also where it wraps, and is shown only this once. It is the only way in when you forget the passphrase.",
		"Es ist ein einziger Schlüssel, auch wenn er umbricht, und er wird nur dieses eine Mal gezeigt. Vergisst du die Passphrase, ist er der einzige Zugang.",
	},
	textRecoveryFirst:     {"Keep the key first, then confirm it.", "Bewahre den Schlüssel zuerst auf und bestätige es dann."},
	textAnswerKept:        {"I have kept it", "Ich habe ihn aufbewahrt"},
	textPassphraseChanged: {"The passphrase is changed.", "Die Passphrase ist geändert."},
	textLocked:            {"The control station is locked. Its keys and hosts are out of memory.", "Die Leitstelle ist gesperrt. Ihre Schlüssel und Hosts sind aus dem Speicher entfernt."},
	textNoAnswer:          {"The control station gave no answer.", "Die Leitstelle gab keine Antwort."},
	textBusyOpen:          {"opening", "wird geöffnet"},
	textBusyChange:        {"changing", "wird geändert"},
	textBusyCommand:       {"working", "läuft"},

	textKeyUpdate:    {"update Qatlas Host", "Qatlas Host aktualisieren"},
	textTitleUpdate:  {"Update Qatlas Host", "Qatlas Host aktualisieren"},
	textAskUpdate:    {"Update Qatlas Host from %s to %s?", "Qatlas Host von %s auf %s aktualisieren?"},
	textWhatUpdate:   {"The release is downloaded from GitHub and installed for the whole computer, and sudo asks for your password. The running interface keeps the old version until you open it again.", "Das Release wird von GitHub geladen und für den ganzen Rechner installiert, und sudo fragt nach deinem Passwort. Die laufende Oberfläche bleibt auf der alten Version, bis du sie neu öffnest."},
	textAnswerUpdate: {"update", "aktualisieren"},
	textBusyUpdate:   {"updating", "wird aktualisiert"},
	textUpdated:      {"Qatlas Host is updated. Quit and open it again to use the new release.", "Qatlas Host ist aktualisiert. Beende die Oberfläche und öffne sie neu, um das neue Release zu nutzen."},
	textUpdateFailed: {"Qatlas Host was not updated: %s", "Qatlas Host wurde nicht aktualisiert: %s"},

	textGeneralSaved:      {"The settings are saved.", "Die Einstellungen sind gespeichert."},
	textGeneralCannotSave: {"The settings cannot be saved here: this device has no place for them.", "Die Einstellungen können hier nicht gespeichert werden: Dieses Gerät hat keinen Ort dafür."},
	textGeneralSaveFailed: {"The settings could not be saved: %s", "Die Einstellungen konnten nicht gespeichert werden: %s"},
	textTitleDiscard:      {"Discard the changes", "Änderungen verwerfen"},
	textAskDiscard:        {"Discard the changes you have not saved?", "Die nicht gespeicherten Änderungen verwerfen?"},
	textWhatDiscard:       {"The form goes back to the values in force.", "Das Formular geht zurück auf die geltenden Werte."},
	textAnswerDiscard:     {"discard", "verwerfen"},

	textCmdOpen:       {"Open %s", "%s öffnen"},
	textCmdLocked:     {"The control station is locked.", "Die Leitstelle ist gesperrt."},
	textCmdPair:       {"pair", "koppeln"},
	textCmdReload:     {"reload", "neu-laden"},
	textCmdDevice:     {"add-device", "gerät-hinzufügen"},
	textCmdRekey:      {"replace-key", "schlüssel-ersetzen"},
	textCmdPassphrase: {"passphrase", "passphrase"},
	textCmdLock:       {"lock", "sperren"},
	textCmdMessages:   {"messages", "meldungen"},
	textCmdHelp:       {"help", "hilfe"},
	textCmdQuit:       {"quit", "beenden"},
	textCmdHost:       {"manage-host", "host-verwalten"},
}

// explains are the one-sentence explanations of the actions that are not standard ones of the kit.
var explains = func() map[kittui.ActionID]tuiparts.Pair {
	notes := map[kittui.ActionID]tuiparts.Pair{
		tuiparts.ActRemoveAll: {"Removes every message.", "Entfernt alle Meldungen."},
		tuiparts.ActUp:        {"Moves the selection or the focus up.", "Bewegt die Auswahl oder den Fokus nach oben."},
		tuiparts.ActDown:      {"Moves the selection or the focus down.", "Bewegt die Auswahl oder den Fokus nach unten."},
		tuiparts.ActLeft:      {"Moves to the previous main point or value.", "Wechselt zum vorigen Hauptpunkt oder Wert."},
		tuiparts.ActRight:     {"Moves to the next main point or value.", "Wechselt zum nächsten Hauptpunkt oder Wert."},
		tuiparts.ActFirst:     {"Jumps to the first entry.", "Springt zum ersten Eintrag."},
		tuiparts.ActLast:      {"Jumps to the last entry.", "Springt zum letzten Eintrag."},
		tuiparts.ActPageUp:    {"Moves the selection up by a page.", "Bewegt die Auswahl um eine Seite nach oben."},
		tuiparts.ActPageDown:  {"Moves the selection down by a page.", "Bewegt die Auswahl um eine Seite nach unten."},
		tuiparts.ActEnter:     {"Opens or confirms the selected entry.", "Öffnet oder bestätigt den gewählten Eintrag."},
		tuiparts.ActNext:      {"Moves to the next field or part of the screen.", "Wechselt zum nächsten Feld oder Teil des Bildschirms."},
		tuiparts.ActPrev:      {"Moves to the previous field or part of the screen.", "Wechselt zum vorigen Feld oder Teil des Bildschirms."},
		tuiparts.ActToggle:    {"Ticks or unticks the selected entry.", "Setzt oder entfernt das Häkchen am gewählten Eintrag."},
		tuiparts.ActOutline:   {"Shows or hides the outline of the help topics.", "Zeigt oder verbirgt die Gliederung der Hilfethemen."},
		tuiparts.ActYes:       {"Confirms the question.", "Bestätigt die Frage."},
		tuiparts.ActNo:        {"Declines the question.", "Lehnt die Frage ab."},
		kittui.ActionNew:      {"Pairs this control station with a host: the token that host made is pasted and traded for a permanent key.", "Koppelt diese Leitstelle mit einem Host: Das Token jenes Hosts wird eingefügt und gegen einen dauerhaften Schlüssel getauscht."},
		kittui.ActionLock:     {"Locks the open control station, whose keys and hosts then leave the memory, or asks for the passphrase of the locked one.", "Sperrt die offene Leitstelle, deren Schlüssel und Hosts dann den Speicher verlassen, oder fragt nach der Passphrase der gesperrten."},
		actRekey:              {"Replaces the key of this control station on every coupled host, without pairing again.", "Ersetzt den Schlüssel dieser Leitstelle auf jedem gekoppelten Host, ohne neu zu koppeln."},
		actPassphrase:         {"Changes the passphrase that opens this control station.", "Ändert die Passphrase, die diese Leitstelle öffnet."},
		actHost:               {"Leaves this interface and opens the one that sets up and manages this host.", "Verlässt diese Oberfläche und öffnet die, die diesen Host einrichtet und verwaltet."},
	}
	maps.Copy(notes, controlview.Notes)
	for _, n := range controlview.SharedNotes {
		notes[n.Action] = n.Text
	}
	return notes
}()

// catalog are the texts of the interface: the shared ones, those of the view with the words of an own station, and its own.
var catalog = sync.OnceValue(func() i18n.Catalogs[kittui.TextID] {
	c := i18n.Catalogs[kittui.TextID]{}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		all := tuiparts.Texts(lang)
		for a, p := range explains {
			all[tuiparts.ExplainID(a)] = tuiparts.Pick(map[kittui.TextID]tuiparts.Pair{"": p}, lang)[""]
		}
		for _, part := range []map[kittui.TextID]string{controlview.Texts(lang), controlview.OwnTexts(lang), tuiparts.Pick(texts, lang)} {
			maps.Copy(all, part)
		}
		c[lang] = all
	}
	return c
})
