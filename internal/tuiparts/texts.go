package tuiparts

import (
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts both interfaces have.
const (
	TextNoValue      kittui.TextID = "value.none"
	TextYes          kittui.TextID = "yes"
	TextNo           kittui.TextID = "no"
	TextAnswerYes    kittui.TextID = "answer.yes"
	TextAnswerCancel kittui.TextID = "answer.cancel"
	TextAnswerClose  kittui.TextID = "answer.close"
	TextFormFix      kittui.TextID = "form.fix"
	TextActionBusy   kittui.TextID = "action.busy"

	TextKeyDetails  kittui.TextID = "key.details"
	TextKeyZone     kittui.TextID = "key.zone"
	TextKeyNext     kittui.TextID = "key.next"
	TextKeyPrev     kittui.TextID = "key.prev"
	TextKeySave     kittui.TextID = "key.save"
	TextKeyTick     kittui.TextID = "key.tick"
	TextFilterKeep  kittui.TextID = "filter.keep"
	TextFilterClear kittui.TextID = "filter.clear"

	TextTitleHostChange kittui.TextID = "title.hostchange"
	TextTitleHostResult kittui.TextID = "title.hostresult"

	TextStateRunning     kittui.TextID = "state.running"
	TextStatePending     kittui.TextID = "state.pending"
	TextStateStopped     kittui.TextID = "state.stopped"
	TextStatePaused      kittui.TextID = "state.paused"
	TextStateRemoved     kittui.TextID = "state.removed"
	TextStateNotDeployed kittui.TextID = "state.notdeployed"

	TextRoleRead    kittui.TextID = "stations.roleread"
	TextRolePropose kittui.TextID = "stations.rolepropose"

	TextServiceDown     kittui.TextID = "hostlog.notrunning"
	TextCardServiceDown kittui.TextID = "card.servicedown"
	TextServiceNoAccess kittui.TextID = "hostlog.noaccess"

	TextAreaPlatform kittui.TextID = "area.platform"
	TextCardsHidden  kittui.TextID = "cards.hidden"

	TextFieldTooltips kittui.TextID = "field.tooltips"
	TextHintTooltips  kittui.TextID = "hint.tooltips"
)

// Pair is a text in English and German.
type Pair [2]string

var texts = map[kittui.TextID]Pair{
	TextFieldTooltips: {"tooltips", "Tooltips"},
	TextHintTooltips: {"What a click does and its key, beside the resting pointer.",
		"Was ein Klick tut und seine Taste, am ruhenden Mauszeiger."},
	TextNoValue:      {"-", "-"},
	TextYes:          {"yes", "ja"},
	TextNo:           {"no", "nein"},
	TextAnswerYes:    {"Yes, do it", "Ja, ausführen"},
	TextAnswerCancel: {"Cancel", "Abbrechen"},
	TextAnswerClose:  {"Close", "Schließen"},
	TextFormFix:      {"Correct the field.", "Korrigiere das Feld."},
	TextActionBusy:   {"Another action is still running. Wait until it has finished.", "Eine andere Aktion läuft noch. Warte, bis sie fertig ist."},

	TextKeyDetails:  {"Details", "Details"},
	TextKeyZone:     {"Zone", "Zone"},
	TextKeyNext:     {"Next field", "Nächstes Feld"},
	TextKeyPrev:     {"Previous field", "Voriges Feld"},
	TextKeySave:     {"Save", "Speichern"},
	TextKeyTick:     {"Tick", "Markieren"},
	TextFilterKeep:  {"keep filter", "Filter behalten"},
	TextFilterClear: {"clear filter", "Filter leeren"},

	TextTitleHostChange: {"Change the host", "Host ändern"},
	TextTitleHostResult: {"Host", "Host"},

	TextStateRunning:     {"running", "läuft"},
	TextStatePending:     {"pending", "ausstehend"},
	TextStateStopped:     {"stopped", "gestoppt"},
	TextStatePaused:      {"paused", "pausiert"},
	TextStateRemoved:     {"removed", "entfernt"},
	TextStateNotDeployed: {"not deployed", "nicht deployt"},

	TextRoleRead:    {"read", "lesen"},
	TextRolePropose: {"propose", "anfragen"},

	TextCardServiceDown: {"The host service is not running, and this interface cannot start it. Host > Services shows its state and its last log lines.",
		"Der Host-Dienst läuft nicht, und diese Oberfläche kann ihn nicht starten. Host > Dienste zeigt seinen Zustand und seine letzten Logzeilen."},
	TextServiceDown:     {"The host service is not running. Start it with sudo systemctl start qhost.", "Der Host-Dienst läuft nicht. Starte ihn mit sudo systemctl start qhost."},
	TextServiceNoAccess: {"Qatlas Host is reserved for administrators (sudo).", "Qatlas Host ist Administratoren vorbehalten (sudo)."},

	TextAreaPlatform: {"Settings", "Einstellungen"},
	TextCardsHidden:  {"More notices need a taller window: %d.", "Weitere Hinweise brauchen ein höheres Fenster: %d."},
}

// Texts are the shared texts in lang.
func Texts(lang i18n.Lang) map[kittui.TextID]string { return Pick(texts, lang) }

// Pick takes the language lang of pairs, English for any that is not German.
func Pick(pairs map[kittui.TextID]Pair, lang i18n.Lang) map[kittui.TextID]string {
	at := 0
	if lang == i18n.German {
		at = 1
	}
	out := make(map[kittui.TextID]string, len(pairs))
	for id, p := range pairs {
		out[id] = p[at]
	}
	return out
}
