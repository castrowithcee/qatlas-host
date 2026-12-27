package controlview

import (
	"maps"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// OwnKeys are the actions only the view has. The key table of the program holds them beside the ones the view shares
// with other pages: rename for a group, and restart, update and deploy of a stack.
func OwnKeys() []kittui.Action {
	return []kittui.Action{act(ActCtlUpdates, kittui.LevelLetter, textKeyCtlUpdates, "I"), act(ActCtlRecipe, kittui.LevelLetter, textKeyCtlRecipe, "p"),
		act(ActCtlService, kittui.LevelLetter, textKeyCtlService, "S"), act(ActCtlWithdraw, kittui.LevelLetter, textKeyCtlWithdraw, "x"),
		act(ActCtlRoute, kittui.LevelLetter, textKeyCtlRoute, "o"), act(ActCtlGroup, kittui.LevelLetter, textKeyCtlGroup, "g"),
		act(ActCtlShowKeys, kittui.LevelLetter, textKeyCtlShowKeys, "s"), act(ActCtlDevice, kittui.LevelLetter, TextKeyCtlDevice, "A"),
		act(ActCtlContainer, kittui.LevelLetter, textKeyCtlContainer, "t"), act(ActCtlCheck, kittui.LevelLetter, textKeyCtlCheck, "G"),
		act(ActCtlMove, kittui.LevelLetter, textKeyMove, "v"), act(ActCtlMoves, kittui.LevelLetter, textKeyMoves, "V"),
		act(ActCtlMoveCancel, kittui.LevelLetter, textKeyMoveCancel, "X"), act(ActCtlProfile, kittui.LevelLetter, textKeyProfile, "F")}
}

// SharedKeys are those shared actions with their usual keys and the words of the view, for a program without other
// pages that have them.
func SharedKeys() []kittui.Action {
	return []kittui.Action{tuiparts.Std(actRename, textKeyCtlGroupRename), act(actStackRestart, kittui.LevelCtrl, textKeyCtlStRestart, "ctrl+r"),
		act(actUpdate, kittui.LevelLetter, textKeyCtlStUpdate, "u"), act(actDeploy, kittui.LevelLetter, textKeyCtlStDeploy, "a")}
}

// Notes are the one-sentence explanations of OwnKeys.
var Notes = map[kittui.ActionID]tuiparts.Pair{
	ActCtlUpdates:    {"Installs updates on the coupled host or refreshes its package list: directly where that host permits it, else as a proposal an administrator there decides.", "Spielt Updates auf dem gekoppelten Host ein oder frischt seine Paketliste auf: direkt, wo der Host es erlaubt, sonst als Vorschlag, über den ein Admin dort entscheidet."},
	ActCtlRecipe:     {"Installs a software recipe on the coupled host or sets it up: directly where that host permits it, else as a proposal an administrator there decides.", "Installiert ein Software-Rezept auf dem gekoppelten Host oder stellt es ein: direkt, wo der Host es erlaubt, sonst als Vorschlag, über den ein Admin dort entscheidet."},
	ActCtlService:    {"Restarts one service on the coupled host: directly where that host permits it, else as a proposal an administrator there decides.", "Startet einen Dienst auf dem gekoppelten Host neu: direkt, wo der Host es erlaubt, sonst als Vorschlag, über den ein Admin dort entscheidet."},
	ActCtlShowKeys:   {"Shows the backup keys this station keeps of the coupled host in plain text, after the sudo password, also when the host cannot be reached.", "Zeigt die Backup-Schlüssel, die diese Leitstelle vom gekoppelten Host verwahrt, im Klartext, nach dem sudo-Passwort, auch wenn der Host nicht erreichbar ist."},
	ActCtlGroup:      {"Puts the marked host into a group, takes it out of its group or starts a new group, after you confirm. A group only orders this list.", "Setzt den markierten Host in eine Gruppe, nimmt ihn aus seiner Gruppe oder beginnt eine neue, nachdem du bestätigt hast. Eine Gruppe ordnet nur diese Liste."},
	ActCtlRoute:      {"Sets how this host reaches the marked coupled host: directly at its address, over qrelay or both, or takes the way over qrelay away, after you confirm. Nothing is sent to the host.", "Legt fest, wie dieser Host den markierten gekoppelten Host erreicht: direkt unter seiner Adresse, über qrelay oder beides, oder entfernt den Weg über qrelay, nachdem du bestätigt hast. Es wird nichts an den Host gesendet."},
	ActCtlContainer:  {"Restarts one container of a stack on the coupled host directly, where that host permits it. There is no proposal for it.", "Startet einen Container eines Stacks auf dem gekoppelten Host direkt neu, wo der Host es erlaubt. Dafür gibt es keinen Vorschlag."},
	ActCtlCheck:      {"Checks a stack of the coupled host for updates again, where that host permits it. There is no proposal for it.", "Prüft einen Stack des gekoppelten Hosts erneut auf Updates, wo der Host es erlaubt. Dafür gibt es keinen Vorschlag."},
	ActCtlMove:       {"Moves stacks of this host to another coupled host, one after the other. You tick them, choose the target and see the comparison before anything is started.", "Zieht Stacks dieses Hosts auf einen anderen gekoppelten Host um, einen nach dem anderen. Du hakst sie an, wählst das Ziel und siehst den Vergleich, bevor etwas beginnt."},
	ActCtlMoves:      {"Shows the moves of stacks this station keeps, running and over.", "Zeigt die Umzüge von Stacks, die diese Leitstelle führt, laufende und beendete."},
	ActCtlMoveCancel: {"Cancels the shown move after a question that says what happens to each stack.", "Bricht den gezeigten Umzug ab, nach einer Rückfrage, die sagt, was mit jedem Stack geschieht."},
	ActCtlProfile:    {"Sends a profile to one or more coupled hosts as a proposal. You tick the hosts, choose the profile and see its text before anything is sent. An administrator decides on each host.", "Schickt ein Profil als Vorschlag an einen oder mehrere gekoppelte Hosts. Du hakst die Hosts an, wählst das Profil und siehst seinen Inhalt, bevor etwas gesendet wird. Auf jedem Host entscheidet ein Admin."},
	ActCtlWithdraw:   {"Withdraws an open proposal of this station on the coupled host.", "Zieht einen offenen Vorschlag dieser Leitstelle auf dem gekoppelten Host zurück."},
	ActCtlDevice:     {"Brings a new device to the hosts of a control station that is coupled already, in three steps on both of them: the text of the new one, the proposals to the hosts, the list of the hosts.", "Bringt ein neues Gerät zu den Hosts einer schon gekoppelten Leitstelle, in drei Schritten auf beiden: der Text des neuen, die Vorschläge an die Hosts, die Liste der Hosts."},
}

// SharedNote is the explanation of a shared action under the word it has in the view.
type SharedNote struct {
	Action kittui.ActionID
	Label  kittui.TextID
	Text   tuiparts.Pair
}

// SharedNotes are the explanations of SharedKeys.
var SharedNotes = []SharedNote{
	{actStackRestart, textKeyCtlStRestart, tuiparts.Pair{"Restarts the stack you choose on the coupled host: directly where that host permits it, else as a proposal an administrator there decides.", "Startet den gewählten Stack auf dem gekoppelten Host neu: direkt, wo der Host es erlaubt, sonst als Vorschlag, über den ein Admin dort entscheidet."}},
	{actUpdate, textKeyCtlStUpdate, tuiparts.Pair{"Updates the stack you choose within its update rule: directly where that host permits it, else as a proposal an administrator there decides.", "Aktualisiert den gewählten Stack innerhalb seiner Update-Regel: direkt, wo der Host es erlaubt, sonst als Vorschlag, über den ein Admin dort entscheidet."}},
	{actDeploy, textKeyCtlStDeploy, tuiparts.Pair{"Proposes to the coupled host to roll out the stack you choose from its repository. Nothing happens there until an administrator approves.", "Schlägt dem gekoppelten Host vor, den gewählten Stack aus seinem Repository auszurollen. Dort geschieht nichts, bis ein Admin freigibt."}},
	{actRename, textKeyCtlGroupRename, tuiparts.Pair{"Renames the group of the marked host or the marked group, after you confirm.", "Benennt die Gruppe des markierten Hosts oder die markierte Gruppe um, nachdem du bestätigt hast."}},
}

// Texts are the texts of the view in lang. The program adds the shared ones of tuiparts.
func Texts(lang i18n.Lang) map[kittui.TextID]string {
	all := tuiparts.Pick(backupKeysTexts, lang)
	maps.Copy(all, tuiparts.Pick(softwareTexts, lang))
	maps.Copy(all, tuiparts.Pick(moveTexts(), lang))
	maps.Copy(all, tuiparts.Pick(deviceTexts, lang))
	maps.Copy(all, tuiparts.Pick(profileTexts, lang))
	maps.Copy(all, tuiparts.Pick(cardTexts, lang))
	parts := []func() map[kittui.TextID]string{controlEnglish, controlReadingsEnglish, ctlFormsEnglish, ctlViewEnglish, ctlStacksEnglish, controlGroupsEnglish, controlRouteEnglish, pairEnglish, rekeyEnglish, ctlDirectEnglish, ctlStackDirectEnglish}
	if lang == i18n.German {
		parts = []func() map[kittui.TextID]string{controlGerman, controlReadingsGerman, ctlFormsGerman, ctlViewGerman, ctlStacksGerman, controlGroupsGerman, controlRouteGerman, pairGerman, rekeyGerman, ctlDirectGerman, ctlStackDirectGerman}
	}
	for _, part := range parts {
		maps.Copy(all, part())
	}
	return all
}
