package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the switch for the answers of a rootless instance about its stacks on Host > Control stations.
const (
	textKeyStationAccess     kittui.TextID = "key.stationaccess"
	textTitleStationAccess   kittui.TextID = "title.stationaccess"
	textFieldStationEngine   kittui.TextID = "field.stationengine"
	textHintStationEngine    kittui.TextID = "hint.stationengine"
	textStationAccessNote    kittui.TextID = "stations.access.note"
	textAskStationAccessOn   kittui.TextID = "ask.stationaccess.on"
	textAskStationAccessOff  kittui.TextID = "ask.stationaccess.off"
	textWhatStationAccessOn  kittui.TextID = "what.stationaccess.on"
	textWhatStationAccessOff kittui.TextID = "what.stationaccess.off"
	textStationAccessDone    kittui.TextID = "stations.access.done"
	textStationAccessFailed  kittui.TextID = "stations.access.failed"
)

func stationAccessEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyStationAccess: "stacks access", textTitleStationAccess: "Stacks of a rootless instance",
		textFieldStationEngine: "Instance", textHintStationEngine: "Instances of users who are no administrator of this host.",
		textStationAccessNote: "Control stations see the stacks of the system engine and of administrators. These rootless instances belong to users who are " +
			"no administrator, so they answer a control station only when you switch them on (yes means they answer):",
		textAskStationAccessOn:  "Let the deploy service of %s answer every control station of this host about its stacks?",
		textAskStationAccessOff: "Stop the deploy service of %s from answering control stations?",
		textWhatStationAccessOn: "Control stations then see name, state, versions and last run of every stack of that instance, and the role propose may propose changes to them. " +
			"Nothing changes in the stacks. The owner of the instance is not asked.",
		textWhatStationAccessOff: "Control stations no longer learn that the instance exists. Proposals they made stay in its list.",
		textStationAccessDone:    "The switch for %s is changed.",
		textStationAccessFailed:  "The switch for the stacks could not be changed.",
	}
}

func stationAccessGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyStationAccess: "Stack-Zugriff", textTitleStationAccess: "Stacks einer rootless Instanz",
		textFieldStationEngine: "Instanz", textHintStationEngine: "Instanzen von Benutzern, die keine Admins dieses Hosts sind.",
		textStationAccessNote: "Leitstellen sehen die Stacks der System-Engine und der Admins. Diese rootless Instanzen gehören Benutzern, die keine Admins sind, " +
			"und antworten einer Leitstelle nur, wenn du sie einschaltest (ja heißt: sie antworten):",
		textAskStationAccessOn:  "Soll der Deploy-Dienst von %s jeder Leitstelle dieses Hosts über seine Stacks antworten?",
		textAskStationAccessOff: "Soll der Deploy-Dienst von %s Leitstellen nicht mehr antworten?",
		textWhatStationAccessOn: "Leitstellen sehen dann Name, Zustand, Versionen und letzten Lauf jedes Stacks dieser Instanz, und die Rolle anfragen darf Änderungen daran vorschlagen. " +
			"An den Stacks ändert sich nichts. Der Besitzer der Instanz wird nicht gefragt.",
		textWhatStationAccessOff: "Leitstellen erfahren dann nicht mehr, dass die Instanz existiert. Ihre bisherigen Vorschläge bleiben in deren Liste.",
		textStationAccessDone:    "Der Schalter für %s ist geändert.",
		textStationAccessFailed:  "Der Schalter für die Stacks ließ sich nicht ändern.",
	}
}
