package controlview

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The texts of Add device and of a host that has not let this control station in yet.
const (
	TextKeyCtlDevice kittui.TextID = "key.ctldevice"

	textTitleCtlDevice    kittui.TextID = "title.ctldevice"
	textLeadCtlDevice     kittui.TextID = "lead.ctldevice"
	textFieldCtlDevStep   kittui.TextID = "field.ctldevstep"
	textHintCtlDevStep    kittui.TextID = "hint.ctldevstep"
	textCtlDevStepName    kittui.TextID = "control.device.step.name"
	textCtlDevStepPropose kittui.TextID = "control.device.step.propose"
	textCtlDevStepList    kittui.TextID = "control.device.step.list"
	textCtlDevFailed      kittui.TextID = "control.device.failed"

	textTitleCtlDevName   kittui.TextID = "title.ctldevicename"
	textLeadCtlDevName    kittui.TextID = "lead.ctldevicename"
	textFieldCtlDevName   kittui.TextID = "field.ctldevicename"
	textHintCtlDevName    kittui.TextID = "hint.ctldevicename"
	textProblemCtlDevName kittui.TextID = "problem.ctldevicename"
	textAskCtlDevName     kittui.TextID = "ask.ctldevicename"
	textWhatCtlDevName    kittui.TextID = "what.ctldevicename"
	textTitleCtlDevShown  kittui.TextID = "title.ctldeviceshown"
	textCtlDevShown       kittui.TextID = "control.device.shown"
	textCtlDevShownNext   kittui.TextID = "control.device.shownnext"
	textCtlDevKey         kittui.TextID = "control.device.key"
	textCtlDevOwnKey      kittui.TextID = "control.device.ownkey"

	textTitleCtlDevText   kittui.TextID = "title.ctldevicetext"
	textLeadCtlDevText    kittui.TextID = "lead.ctldevicetext"
	textFieldCtlDevText   kittui.TextID = "field.ctldevicetext"
	textHintCtlDevText    kittui.TextID = "hint.ctldevicetext"
	textProblemCtlDevText kittui.TextID = "problem.ctldevicetext"
	textTitleCtlDevRole   kittui.TextID = "title.ctldevicerole"
	textLeadCtlDevRole    kittui.TextID = "lead.ctldevicerole"
	textFieldCtlDevice    kittui.TextID = "field.ctldevice"
	textFieldCtlDevKey    kittui.TextID = "field.ctldevicekey"
	textFieldCtlDevRole   kittui.TextID = "field.ctldevicerole"
	textHintCtlDevRole    kittui.TextID = "hint.ctldevicerole"
	textCtlDevRoleOpen    kittui.TextID = "control.device.roleopen"
	textProblemCtlDevRole kittui.TextID = "problem.ctldevicerole"
	textFieldCtlDevGroup  kittui.TextID = "field.ctldevicegroup"
	textHintCtlDevGroup   kittui.TextID = "hint.ctldevicegroup"
	textCtlDevAll         kittui.TextID = "control.device.allhosts"
	textTitleCtlDevAsk    kittui.TextID = "title.ctldeviceask"
	textAskCtlDevPropose  kittui.TextID = "ask.ctldevicepropose"
	textAskCtlDevList     kittui.TextID = "ask.ctldevicelist"
	textWhatCtlDevPropose kittui.TextID = "what.ctldevicepropose"
	textTitleCtlDevList   kittui.TextID = "title.ctldevicelist"
	textCtlDevListOf      kittui.TextID = "control.device.listof"
	textCtlDevListNext    kittui.TextID = "control.device.listnext"

	textTitleCtlDevImport kittui.TextID = "title.ctldeviceimport"
	textLeadCtlDevImport  kittui.TextID = "lead.ctldeviceimport"
	textFieldCtlDevList   kittui.TextID = "field.ctldevicelist"
	textHintCtlDevList    kittui.TextID = "hint.ctldevicelist"
	textProblemCtlDevList kittui.TextID = "problem.ctldevicelist"
	textTitleCtlDevTake   kittui.TextID = "title.ctldevicetake"
	textAskCtlDevImport   kittui.TextID = "ask.ctldeviceimport"
	textAskCtlDevAgain    kittui.TextID = "ask.ctldeviceagain"
	textWhatCtlDevImport  kittui.TextID = "what.ctldeviceimport"
	textCtlDevTaken       kittui.TextID = "control.device.taken"

	textCtlDevHostNew      kittui.TextID = "control.device.host.new"
	textCtlDevHostUpdated  kittui.TextID = "control.device.host.updated"
	textCtlDevHostKept     kittui.TextID = "control.device.host.kept"
	textCtlDevHostConflict kittui.TextID = "control.device.host.conflict"
	textCtlDevHostSkipped  kittui.TextID = "control.device.host.skipped"

	textCtlDevGets        kittui.TextID = "control.device.gets"
	textCtlDevNotProposed kittui.TextID = "control.device.notproposed"
	textCtlDevNotRead     kittui.TextID = "control.device.notread"
	textCtlDevUnclear     kittui.TextID = "control.device.unclear"
	textCtlDevTokenOnly   kittui.TextID = "control.device.tokenonly"
	textCtlDevAdmitted    kittui.TextID = "control.device.admitted"
	textCtlDevWhyOld      kittui.TextID = "control.device.why.old"
	textCtlDevWhyConflict kittui.TextID = "control.device.why.conflict"

	textCtlDevNextOpen      kittui.TextID = "control.device.next.open"
	textCtlDevNextOpenHere  kittui.TextID = "control.device.next.openhere"
	textCtlDevNextApplied   kittui.TextID = "control.device.next.applied"
	textCtlDevNextToken     kittui.TextID = "control.device.next.token"
	textCtlDevNextTokenHere kittui.TextID = "control.device.next.tokenhere"
	textCtlDevNextAgain     kittui.TextID = "control.device.next.again"
	textCtlDevNextAgainHere kittui.TextID = "control.device.next.againhere"
	textCtlDevNextUpdate    kittui.TextID = "control.device.next.update"
	textCtlDevNextRefused   kittui.TextID = "control.device.next.refused"
	textCtlDevNextConflict  kittui.TextID = "control.device.next.conflict"

	textCtlWaitWhy     kittui.TextID = "control.waiting.why"
	textCtlWaitList    kittui.TextID = "control.waiting.list"
	textCtlFAdmission  kittui.TextID = "control.f.admission"
	textCtlWhyWaiting  kittui.TextID = "ctlp.why.waiting"
	textCtlNextWaiting kittui.TextID = "ctlp.next.waiting"
)

var deviceTexts = map[kittui.TextID]tuiparts.Pair{
	TextKeyCtlDevice: {"add device", "Gerät hinzufügen"},

	textTitleCtlDevice: {"Add device", "Gerät hinzufügen"},
	textLeadCtlDevice: {
		"A new control station, on a server or on your own computer, gets the hosts and groups of one that is coupled already. It keeps a key of its own, and each host decides itself whether it lets it in.",
		"Eine neue Leitstelle, auf einem Server oder auf deinem eigenen Rechner, bekommt die Hosts und Gruppen einer schon gekoppelten. Sie behält ihren eigenen Schlüssel, und jeder Host entscheidet selbst, ob er sie zulässt.",
	},
	textFieldCtlDevStep: {"This control station", "Diese Leitstelle"},
	textHintCtlDevStep: {
		"First the new device makes its text, then the coupled control station makes the list of the hosts from it, then the new device takes that list.",
		"Zuerst macht das neue Gerät seinen Text, dann macht die gekoppelte Leitstelle daraus die Liste der Hosts, dann übernimmt das neue Gerät diese Liste.",
	},
	textCtlDevStepName:    {"is new: make its text", "ist neu: ihren Text erzeugen"},
	textCtlDevStepPropose: {"is coupled: propose a new device", "ist gekoppelt: neues Gerät vorschlagen"},
	textCtlDevStepList:    {"is new: take the list of hosts", "ist neu: Liste der Hosts übernehmen"},
	textCtlDevFailed:      {"Adding the device did not work", "Das Hinzufügen des Geräts hat nicht geklappt"},

	textTitleCtlDevName: {"Text of this device", "Text dieses Geräts"},
	textLeadCtlDevName: {
		"The text holds the name and the public keys of this control station and no secret. No host is contacted.",
		"Der Text enthält den Namen und die öffentlichen Schlüssel dieser Leitstelle und kein Geheimnis. Es wird kein Host kontaktiert.",
	},
	textFieldCtlDevName: {"Name", "Name"},
	textHintCtlDevName: {
		"The hosts list this control station under it: 1 to 32 lowercase letters, digits and dashes, such as laptop.",
		"Unter ihm führen die Hosts diese Leitstelle: 1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche, etwa laptop.",
	},
	textProblemCtlDevName: {
		"The name has 1 to 32 lowercase letters, digits and dashes and starts with a letter or digit.",
		"Der Name hat 1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche und beginnt mit einem Buchstaben oder einer Ziffer.",
	},
	textAskCtlDevName: {"Make the text of this control station as the new device %s?", "Den Text dieser Leitstelle als neues Gerät %s erzeugen?"},
	textWhatCtlDevName: {
		"The keys of this control station are made if there are none yet. The text can be made again at any time.",
		"Die Schlüssel dieser Leitstelle entstehen, falls es noch keine gibt. Der Text lässt sich jederzeit neu erzeugen.",
	},
	textTitleCtlDevShown: {"Text for the coupled control station", "Text für die gekoppelte Leitstelle"},
	textCtlDevShown:      {"This device is %s", "Dieses Gerät heißt %s"},
	textCtlDevShownNext: {
		"Copy the text below, from qhost- to the point at its end, and choose 'add device' on the control station that is coupled already. Compare the name and the key there. Then come back with the list it makes.",
		"Kopiere den Text unten, von qhost- bis zum Punkt am Ende, und wähle auf der schon gekoppelten Leitstelle 'Gerät hinzufügen'. Vergleiche dort Namen und Schlüssel. Komm dann mit der Liste zurück, die sie erzeugt.",
	},
	textCtlDevKey:    {"Key of the device: %s", "Schlüssel des Geräts: %s"},
	textCtlDevOwnKey: {"The list is for the key of this control station: %s", "Die Liste ist für den Schlüssel dieser Leitstelle: %s"},

	textTitleCtlDevText: {"Propose a new device", "Neues Gerät vorschlagen"},
	textLeadCtlDevText: {
		"Paste the text the new device made. Its name and key show next, and nothing is sent yet.",
		"Füge den Text ein, den das neue Gerät erzeugt hat. Danach siehst du seinen Namen und Schlüssel, gesendet wird noch nichts.",
	},
	textFieldCtlDevText:   {"Text of the new device", "Text des neuen Geräts"},
	textHintCtlDevText:    {"The whole text, from qhost-device- to the point at its end. Line breaks do not matter.", "Der ganze Text, von qhost-device- bis zum Punkt am Ende. Zeilenumbrüche stören nicht."},
	textProblemCtlDevText: {"This text cannot be used: %s.", "Dieser Text ist nicht verwendbar: %s."},
	textTitleCtlDevRole:   {"Role of the new device", "Rolle des neuen Geräts"},
	textLeadCtlDevRole: {
		"Compare the name and the key with what the new device shows itself. Next this control station asks its hosts how the device stands there, for which sudo may want your password. Nothing is proposed before you confirm.",
		"Vergleiche Namen und Schlüssel mit dem, was das neue Gerät selbst zeigt. Als Nächstes fragt diese Leitstelle ihre Hosts, wie das Gerät dort steht, dafür kann sudo dein Passwort verlangen. Vorgeschlagen wird erst, wenn du bestätigst.",
	},
	textFieldCtlDevice:  {"New device", "Neues Gerät"},
	textFieldCtlDevKey:  {"Its key", "Sein Schlüssel"},
	textFieldCtlDevRole: {"Role on the hosts", "Rolle auf den Hosts"},
	textHintCtlDevRole: {
		"Read only looks. Propose also sends proposals, and no more than this control station may.",
		"Lesen sieht nur an. Anfragen sendet auch Vorschläge, und nie mehr, als diese Leitstelle darf.",
	},
	textCtlDevRoleOpen:    {"please choose", "bitte wählen"},
	textProblemCtlDevRole: {"Choose the role the device gets on the hosts.", "Wähle die Rolle, die das Gerät auf den Hosts bekommt."},
	textFieldCtlDevGroup:  {"Hosts", "Hosts"},
	textHintCtlDevGroup:   {"All hosts, or those of one group only.", "Alle Hosts oder nur die einer Gruppe."},
	textCtlDevAll:         {"all hosts", "alle Hosts"},
	textTitleCtlDevAsk:    {"Propose the device to the hosts", "Gerät den Hosts vorschlagen"},
	textAskCtlDevPropose:  {"Propose the device %s with the role %s? Hosts that get the proposal: %d.", "Das Gerät %s mit der Rolle %s vorschlagen? Hosts, die den Vorschlag bekommen: %d."},
	textAskCtlDevList:     {"Make the list of the hosts for the device %s? No host gets a proposal now.", "Die Liste der Hosts für das Gerät %s erzeugen? Kein Host bekommt jetzt einen Vorschlag."},
	textWhatCtlDevPropose: {
		"A proposal gives no access: an administrator of each host decides there. Then the list of the hosts appears, with addresses, host keys and groups and no secret. Permissions and kept backup keys of this control station do not go along.",
		"Ein Vorschlag gibt keinen Zugang: Ein Admin jedes Hosts entscheidet dort. Danach erscheint die Liste der Hosts, mit Adressen, Host-Schlüsseln und Gruppen und ohne Geheimnis. Berechtigungen und verwahrte Backup-Schlüssel dieser Leitstelle gehen nicht mit.",
	},
	textTitleCtlDevList: {"List for the new device", "Liste für das neue Gerät"},
	textCtlDevListOf:    {"The list of the hosts for %s", "Die Liste der Hosts für %s"},
	textCtlDevListNext: {
		"Copy the text at the end, from qhost- to the point, and choose 'add device' on %s again to take it. This step can be done again at any time: it sends nothing twice and makes a list with the states at that time.",
		"Kopiere den Text am Ende, von qhost- bis zum Punkt, und wähle auf %s wieder 'Gerät hinzufügen', um ihn zu übernehmen. Dieser Schritt lässt sich jederzeit wiederholen: Er sendet nichts doppelt und erzeugt eine Liste mit dem Stand von dann.",
	},

	textTitleCtlDevImport: {"Take the list of hosts", "Liste der Hosts übernehmen"},
	textLeadCtlDevImport: {
		"Paste the list the coupled control station made for this device. What it changes here shows first.",
		"Füge die Liste ein, die die gekoppelte Leitstelle für dieses Gerät erzeugt hat. Zuerst siehst du, was sie hier ändert.",
	},
	textFieldCtlDevList:   {"List of the hosts", "Liste der Hosts"},
	textHintCtlDevList:    {"The whole text, from qhost-hosts- to the point at its end. Line breaks do not matter.", "Der ganze Text, von qhost-hosts- bis zum Punkt am Ende. Zeilenumbrüche stören nicht."},
	textProblemCtlDevList: {"This list cannot be used: %s.", "Diese Liste ist nicht verwendbar: %s."},
	textTitleCtlDevTake:   {"Take over the hosts", "Hosts übernehmen"},
	textAskCtlDevImport:   {"Take over the hosts of this list? New ones: %d.", "Die Hosts dieser Liste übernehmen? Neue: %d."},
	textAskCtlDevAgain:    {"Take the states of this list and ask the hosts now? No host is new.", "Den Stand dieser Liste übernehmen und die Hosts jetzt fragen? Kein Host ist neu."},
	textWhatCtlDevImport: {
		"New hosts come with their group and wait here until they let this control station in. A host that is coupled already is never changed. Each host is asked now and has to show the host key of the list, otherwise nothing is sent.",
		"Neue Hosts kommen mit ihrer Gruppe und warten hier, bis sie diese Leitstelle zulassen. Ein schon gekoppelter Host wird nie geändert. Jeder Host wird jetzt gefragt und muss den Host-Schlüssel der Liste zeigen, sonst wird nichts gesendet.",
	},
	textCtlDevTaken: {"The list is taken over", "Die Liste ist übernommen"},

	textCtlDevHostNew:      {"new", "neu"},
	textCtlDevHostUpdated:  {"waits here already, with a newer state", "wartet hier schon, mit neuerem Stand"},
	textCtlDevHostKept:     {"here already, stays as it is", "schon hier, bleibt unverändert"},
	textCtlDevHostConflict: {"stays out, another host key at this address", "bleibt weg, anderer Host-Schlüssel an dieser Adresse"},
	textCtlDevHostSkipped:  {"stays out, %s", "bleibt weg, %s"},

	textCtlDevGets:        {"gets the proposal", "bekommt den Vorschlag"},
	textCtlDevNotProposed: {"not proposed", "nicht vorgeschlagen"},
	textCtlDevNotRead:     {"not read", "nicht gelesen"},
	textCtlDevUnclear:     {"unclear", "unklar"},
	textCtlDevTokenOnly:   {"only with a token", "nur mit einem Token"},
	textCtlDevAdmitted:    {"lets this control station in", "lässt diese Leitstelle zu"},
	textCtlDevWhyOld:      {"That host has an earlier release of Qatlas Host, which takes no device from a control station.", "Jener Host hat eine frühere Version von Qatlas Host, die kein Gerät von einer Leitstelle annimmt."},
	textCtlDevWhyConflict: {
		"This control station is coupled with a host at this address that has another host key. That one stays.",
		"Diese Leitstelle ist unter dieser Adresse mit einem Host gekoppelt, der einen anderen Host-Schlüssel hat. Der bleibt.",
	},

	textCtlDevNextOpen: {
		"An administrator of the host compares the key and applies the proposal there under Overview > Proposals.",
		"Ein Admin des Hosts vergleicht den Schlüssel und übernimmt den Vorschlag dort unter Übersicht > Vorschläge.",
	},
	textCtlDevNextOpenHere: {
		"An administrator of the host compares the key of this control station and applies the proposal there under Overview > Proposals. The next query then gets in, {reload} asks now.",
		"Ein Admin des Hosts vergleicht den Schlüssel dieser Leitstelle und übernimmt den Vorschlag dort unter Übersicht > Vorschläge. Die nächste Abfrage kommt dann durch, {reload} fragt sofort.",
	},
	textCtlDevNextApplied: {
		"Press {reload} to ask the host now. If it still does not let this control station in, the access was removed there since.",
		"Frage den Host mit {reload} sofort ab. Lässt er diese Leitstelle weiter nicht zu, wurde der Zugang dort inzwischen entfernt.",
	},
	textCtlDevNextToken: {
		"An administrator of the host makes a token for the device there under Host > Control stations, and you pair the device with it.",
		"Ein Admin des Hosts erzeugt dort unter Host > Leitstellen ein Token für das Gerät, und du koppelst das Gerät damit.",
	},
	textCtlDevNextTokenHere: {
		"To couple it anyway, an administrator of the host makes a token there under Host > Control stations, and you pair here with it under Host > Control stations.",
		"Um ihn trotzdem zu koppeln, erzeugt ein Admin des Hosts dort unter Host > Leitstellen ein Token, und du koppelst hier unter Host > Leitstellen damit.",
	},
	textCtlDevNextAgain: {
		"Do this step again: it looks first and sends only what is missing.",
		"Wiederhole diesen Schritt: Er sieht zuerst nach und sendet nur, was fehlt.",
	},
	textCtlDevNextAgainHere: {
		"Propose this device again on the control station that made the list, and take its new list here.",
		"Schlage dieses Gerät auf der Leitstelle, die die Liste erzeugt hat, noch einmal vor und übernimm hier ihre neue Liste.",
	},
	textCtlDevNextUpdate: {"Update Qatlas Host there and do this step again.", "Aktualisiere Qatlas Host dort und wiederhole diesen Schritt."},
	textCtlDevNextRefused: {
		"Correct what the message names. If the name is taken there, make a new text on the device with another name. Then do this step again.",
		"Behebe, was die Meldung nennt. Ist der Name dort vergeben, erzeuge auf dem Gerät einen neuen Text mit einem anderen Namen. Wiederhole dann diesen Schritt.",
	},
	textCtlDevNextConflict: {
		"Find out which of the two host keys is right before you use either host.",
		"Finde heraus, welcher der beiden Host-Schlüssel stimmt, bevor du einen der Hosts nutzt.",
	},

	textCtlWaitWhy: {
		"This host came with the list of another control station and has not let this one in yet. The state above is the last one that list named. Only the host decides.",
		"Dieser Host kam mit der Liste einer anderen Leitstelle und hat diese noch nicht zugelassen. Der Zustand oben ist der letzte, den die Liste nannte. Es entscheidet nur der Host.",
	},
	textCtlWaitList: {
		"Waiting for admission: a host has not let this control station in yet. Its view shows the next step.",
		"Wartet auf Zulassung: Ein Host hat diese Leitstelle noch nicht zugelassen. Seine Ansicht zeigt den nächsten Schritt.",
	},
	textCtlFAdmission: {"Admission", "Zulassung"},
	textCtlWhyWaiting: {"The host has not let this control station in yet. Nothing was sent.", "Der Host hat diese Leitstelle noch nicht zugelassen. Es wurde nichts gesendet."},
	textCtlNextWaiting: {
		"An administrator of that host applies the proposal for this control station first, there under Overview > Proposals. Then try again.",
		"Ein Admin jenes Hosts übernimmt zuerst den Vorschlag für diese Leitstelle, dort unter Übersicht > Vorschläge. Versuche es dann noch einmal.",
	},
}
