package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the ways to a coupled host: the form of the route, the fields of the way over qrelay and its failures.
const (
	textKeyCtlRoute kittui.TextID = "key.ctlroute"

	textTitleCtlRoute       kittui.TextID = "title.ctlroute"
	textLeadCtlRoute        kittui.TextID = "lead.ctlroute"
	textFieldCtlRouteWhat   kittui.TextID = "field.ctlroutewhat"
	textHintCtlRouteWhat    kittui.TextID = "hint.ctlroutewhat"
	textCtlRouteSet         kittui.TextID = "ctlroute.set"
	textCtlRouteClear       kittui.TextID = "ctlroute.clear"
	textFieldCtlRouteAddr   kittui.TextID = "field.ctlrouteaddr"
	textHintCtlRouteAddr    kittui.TextID = "hint.ctlrouteaddr"
	textFieldRelayPerson    kittui.TextID = "field.relayperson"
	textHintRelayPerson     kittui.TextID = "hint.relayperson"
	textFieldRelayMachine   kittui.TextID = "field.relaymachine"
	textHintRelayMachine    kittui.TextID = "hint.relaymachine"
	textFieldRelayService   kittui.TextID = "field.relayservice"
	textHintRelayService    kittui.TextID = "hint.relayservice"
	textFieldRelayOnly      kittui.TextID = "field.relayonly"
	textHintRelayOnly       kittui.TextID = "hint.relayonly"
	textProblemRelayNames   kittui.TextID = "problem.relaynames"
	textProblemRelayOnly    kittui.TextID = "problem.relayonly"
	textProblemRouteBoth    kittui.TextID = "problem.routeboth"
	textProblemRouteNoRelay kittui.TextID = "problem.routenorelay"
	textProblemRouteLast    kittui.TextID = "problem.routelast"

	textAskCtlRouteSet   kittui.TextID = "ask.ctlrouteset"
	textAskCtlRouteClear kittui.TextID = "ask.ctlrouteclear"
	textCtlRouteRelayAs  kittui.TextID = "ctlroute.relayas"
	textCtlRouteOnly     kittui.TextID = "ctlroute.only"
	textCtlRouteAt       kittui.TextID = "ctlroute.at"
	textWhatCtlRoute     kittui.TextID = "what.ctlroute"
	textCtlRouteFailed   kittui.TextID = "ctlroute.failed"

	textAskStationPairRelay  kittui.TextID = "ask.stationpairrelay"
	textStationPairRelayNote kittui.TextID = "stations.pairrelaynote"
	textStationPairedRelay   kittui.TextID = "stations.pairedrelay"

	textColCtlRoute  kittui.TextID = "control.col.route"
	textCtlFRoute    kittui.TextID = "control.f.route"
	textCtlFRelay    kittui.TextID = "control.f.relay"
	textCtlWayDirect kittui.TextID = "control.way.direct"
	textCtlWayRelay  kittui.TextID = "control.way.relay"

	textCtlShortRelayMissing  kittui.TextID = "control.short.relaymissing"
	textCtlShortRelayDenied   kittui.TextID = "control.short.relaydenied"
	textCtlShortRelayNotFound kittui.TextID = "control.short.relaynotfound"
	textCtlShortRelayDown     kittui.TextID = "control.short.relaydown"
	textCtlWhyRelayMissing    kittui.TextID = "control.why.relaymissing"
	textCtlWhyRelayDenied     kittui.TextID = "control.why.relaydenied"
	textCtlWhyRelayNotFound   kittui.TextID = "control.why.relaynotfound"
	textCtlWhyRelayDown       kittui.TextID = "control.why.relaydown"
	textCtlWhyBoth            kittui.TextID = "control.why.both"
	textCtlRelaySaid          kittui.TextID = "control.why.relaysaid"
	textCtlNextRelayMissing   kittui.TextID = "control.next.relaymissing"
	textCtlNextRelayDenied    kittui.TextID = "control.next.relaydenied"
	textCtlNextRelayNotFound  kittui.TextID = "control.next.relaynotfound"
	textCtlNextRelayDown      kittui.TextID = "control.next.relaydown"
)

func controlRouteEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlRoute: "way", textTitleCtlRoute: "Way to the host",
		textLeadCtlRoute: "How this control station reaches the host: directly at its address, over qrelay, or both. With both, the direct way is tried first and qrelay when no connection comes about. " +
			"The host key is checked on each way, and a wrong key never leads to the other way. Nothing is sent to the host.",
		textFieldCtlRouteWhat: "Change", textHintCtlRouteWhat: "Set the ways named below, or take the way over qrelay away.",
		textCtlRouteSet: "set the ways", textCtlRouteClear: "take qrelay away",
		textFieldCtlRouteAddr: "Direct address", textHintCtlRouteAddr: "Host name or IP address of the host, with the SSH port unless it is 22. Empty keeps the address as it is.",
		textFieldRelayPerson: "Person in qrelay", textHintRelayPerson: "The person whose machine the host is, as 'qrelay right list' shows it.",
		textFieldRelayMachine: "Machine in qrelay", textHintRelayMachine: "The machine of that person that is the host.",
		textFieldRelayService: "Service in qrelay", textHintRelayService: "The name under which that machine shares its SSH server in qrelay, usually ssh.",
		textFieldRelayOnly:      "Only over qrelay",
		textHintRelayOnly:       "Yes: do not use a direct address, only qrelay. Needed when the address leads to another computer from here, such as a private address of your own network.",
		textProblemRelayNames:   "Person, machine and service each need 1 to 200 printable characters, none starting with a hyphen, and person and machine go together.",
		textProblemRelayOnly:    "Only over qrelay needs the way over qrelay: give a person and a machine.",
		textProblemRouteBoth:    "Only over qrelay takes the direct address away: leave this field as it is.",
		textProblemRouteNoRelay: "This host has no way over qrelay to take away.",
		textProblemRouteLast:    "This host has no direct address, so it would have none left. Set one first.",

		textAskCtlRouteSet:   "Change the way to the host %s: %s?",
		textAskCtlRouteClear: "Take the way over qrelay away from the host %s?",
		textCtlRouteRelayAs:  "over qrelay as %s",
		textCtlRouteOnly:     "over qrelay only",
		textCtlRouteAt:       "directly at %s",
		textWhatCtlRoute: "This only changes how this control station reaches the host. Nothing is sent to it. With both ways the direct one is tried first, for 5 seconds, " +
			"and qrelay when no connection comes about. The host key is checked on each way, and a wrong key never leads to the other way.",
		textCtlRouteFailed: "The way was not changed",

		textAskStationPairRelay:  "Pair with the host %s over qrelay only, as its control station %s?",
		textStationPairRelayNote: "Way over qrelay: %s. The address in the token is not used.",
		textStationPairedRelay:   "Paired with %s over qrelay",

		textColCtlRoute: "Way", textCtlFRoute: "Way used last", textCtlFRelay: "Over qrelay",
		textCtlWayDirect: "direct", textCtlWayRelay: "qrelay",

		textCtlShortRelayMissing: "qrelay missing", textCtlShortRelayDenied: "qrelay denied", textCtlShortRelayNotFound: "not in qrelay", textCtlShortRelayDown: "not over qrelay",
		textCtlWhyRelayMissing:   "The program qrelay is not installed on this computer.",
		textCtlWhyRelayDenied:    "qrelay does not let this control station connect: its user lacks the right or the access to the client of qrelay.",
		textCtlWhyRelayNotFound:  "qrelay knows no such service, person or machine.",
		textCtlWhyRelayDown:      "The host is not reached over qrelay: its client does not run here, the machine is offline or its SSH server does not answer.",
		textCtlWhyBoth:           "Both ways failed: there is no direct connection, and",
		textCtlRelaySaid:         "qrelay said: %s",
		textCtlNextRelayMissing:  "Install qrelay on this computer and set up its client, then press {reload}.",
		textCtlNextRelayDenied:   "The host service connects as the user qhost, which may not use qrelay, and Qatlas Host cannot grant that from here. An administrator of this server puts the user into the group of qrelay, assigns the right and restarts the host service. Then press {reload}.",
		textCtlNextRelayNotFound: "Check the service, person and machine with 'qrelay right list', correct them with {ctlroute}, then press {reload}.",
		textCtlNextRelayDown:     "Check with 'qrelay status' that the client of qrelay runs on this computer and is connected and that the other host is on, then press {reload}.",
	}
}

func controlRouteGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlRoute: "Weg", textTitleCtlRoute: "Weg zum Host",
		textLeadCtlRoute: "Wie diese Leitstelle den Host erreicht: direkt unter seiner Adresse, über qrelay oder beides. Bei beidem wird zuerst der direkte Weg versucht und qrelay, wenn keine Verbindung zustande kommt. " +
			"Der Host-Schlüssel wird auf jedem Weg geprüft, und ein falscher führt nie zum anderen Weg. Es wird nichts an den Host gesendet.",
		textFieldCtlRouteWhat: "Änderung", textHintCtlRouteWhat: "Die unten genannten Wege setzen oder den Weg über qrelay entfernen.",
		textCtlRouteSet: "Wege setzen", textCtlRouteClear: "qrelay entfernen",
		textFieldCtlRouteAddr: "Direkte Adresse", textHintCtlRouteAddr: "Rechnername oder IP-Adresse des Hosts, mit dem SSH-Port, wenn er nicht 22 ist. Leer lässt die Adresse, wie sie ist.",
		textFieldRelayPerson: "Person in qrelay", textHintRelayPerson: "Die Person, deren Rechner der Host ist, wie 'qrelay right list' sie zeigt.",
		textFieldRelayMachine: "Rechner in qrelay", textHintRelayMachine: "Der Rechner dieser Person, der der Host ist.",
		textFieldRelayService: "Dienst in qrelay", textHintRelayService: "Der Name, unter dem dieser Rechner seinen SSH-Server in qrelay freigibt, meist ssh.",
		textFieldRelayOnly:      "Nur über qrelay",
		textHintRelayOnly:       "Ja: keine direkte Adresse nutzen, nur qrelay. Nötig, wenn die Adresse von hier aus zu einem anderen Rechner führt, etwa eine private Adresse im eigenen Netz.",
		textProblemRelayNames:   "Person, Rechner und Dienst brauchen je 1 bis 200 druckbare Zeichen und beginnen nicht mit einem Bindestrich. Person und Rechner gehören zusammen.",
		textProblemRelayOnly:    "Nur über qrelay braucht den Weg über qrelay: gib Person und Rechner an.",
		textProblemRouteBoth:    "Nur über qrelay nimmt die direkte Adresse weg: lass dieses Feld, wie es ist.",
		textProblemRouteNoRelay: "Dieser Host hat keinen Weg über qrelay, der zu entfernen wäre.",
		textProblemRouteLast:    "Dieser Host hat keine direkte Adresse und behielte keinen Weg. Setze zuerst eine.",

		textAskCtlRouteSet:   "Den Weg zum Host %s ändern: %s?",
		textAskCtlRouteClear: "Den Weg über qrelay vom Host %s entfernen?",
		textCtlRouteRelayAs:  "über qrelay als %s",
		textCtlRouteOnly:     "nur über qrelay",
		textCtlRouteAt:       "direkt unter %s",
		textWhatCtlRoute: "Das ändert nur, wie diese Leitstelle den Host erreicht. Es wird nichts an ihn gesendet. Bei beiden Wegen wird zuerst der direkte 5 Sekunden lang versucht " +
			"und qrelay, wenn keine Verbindung zustande kommt. Der Host-Schlüssel wird auf jedem Weg geprüft, und ein falscher führt nie zum anderen Weg.",
		textCtlRouteFailed: "Der Weg wurde nicht geändert",

		textAskStationPairRelay:  "Mit dem Host %s nur über qrelay als seine Leitstelle %s koppeln?",
		textStationPairRelayNote: "Weg über qrelay: %s. Die Adresse im Token wird nicht genutzt.",
		textStationPairedRelay:   "Gekoppelt mit %s über qrelay",

		textColCtlRoute: "Weg", textCtlFRoute: "Zuletzt genutzter Weg", textCtlFRelay: "Über qrelay",
		textCtlWayDirect: "direkt", textCtlWayRelay: "qrelay",

		textCtlShortRelayMissing: "qrelay fehlt", textCtlShortRelayDenied: "qrelay verweigert", textCtlShortRelayNotFound: "nicht in qrelay", textCtlShortRelayDown: "nicht über qrelay",
		textCtlWhyRelayMissing:   "Das Programm qrelay ist auf diesem Rechner nicht installiert.",
		textCtlWhyRelayDenied:    "qrelay lässt diese Leitstelle nicht verbinden: Ihr Benutzer hat nicht das Recht oder nicht den Zugang zum Client von qrelay.",
		textCtlWhyRelayNotFound:  "qrelay kennt keinen solchen Dienst, keine solche Person oder keinen solchen Rechner.",
		textCtlWhyRelayDown:      "Der Host ist über qrelay nicht erreichbar: Sein Client läuft hier nicht, der Rechner ist offline oder sein SSH-Server antwortet nicht.",
		textCtlWhyBoth:           "Beide Wege sind gescheitert: Es gibt keine direkte Verbindung, und",
		textCtlRelaySaid:         "qrelay meldete: %s",
		textCtlNextRelayMissing:  "Installiere qrelay auf diesem Rechner und richte seinen Client ein, dann drücke {reload}.",
		textCtlNextRelayDenied:   "Der Host-Dienst verbindet als Benutzer qhost, der qrelay nicht nutzen darf, und Qatlas Host kann das von hier aus nicht vergeben. Ein Administrator dieses Servers nimmt den Benutzer in die Gruppe von qrelay auf, ordnet das Recht zu und startet den Host-Dienst neu. Dann drücke {reload}.",
		textCtlNextRelayNotFound: "Prüfe Dienst, Person und Rechner mit 'qrelay right list', korrigiere sie mit {ctlroute}, dann drücke {reload}.",
		textCtlNextRelayDown:     "Prüfe mit 'qrelay status', dass der Client von qrelay auf diesem Rechner läuft und verbunden ist und dass der andere Host an ist, dann drücke {reload}.",
	}
}
