package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of pairing on Host > Control stations: the token an invitation makes and the form that redeems it.
const (
	textKeyInvite kittui.TextID = "key.stationinvite"

	textTitleStationInvite kittui.TextID = "title.stationinvite"
	textTitleStationToken  kittui.TextID = "title.stationtoken"

	textFieldStationID      kittui.TextID = "field.stationid"
	textFieldStationExpires kittui.TextID = "field.stationexpires"
	textFieldStationAddress kittui.TextID = "field.stationaddress"
	textFieldStationRole    kittui.TextID = "field.stationrole"
	textHintStationRole     kittui.TextID = "hint.stationrole"
	textFieldStationKeep    kittui.TextID = "field.stationkeep"
	textHintStationKeep     kittui.TextID = "hint.stationkeep"
	textWhatStationKeepYes  kittui.TextID = "what.stationkeepyes"
	textWhatStationKeepNo   kittui.TextID = "what.stationkeepno"
	textHintStationID       kittui.TextID = "hint.stationid"
	textHintStationExpires  kittui.TextID = "hint.stationexpires"
	textHintStationAddress  kittui.TextID = "hint.stationaddress"
	textLeadStationInvite   kittui.TextID = "lead.stationinvite"

	textProblemStationID      kittui.TextID = "problem.stationid"
	textProblemStationTaken   kittui.TextID = "problem.stationtaken"
	textProblemStationExpires kittui.TextID = "problem.stationexpires"

	textAskStationInvite    kittui.TextID = "ask.stationinvite"
	textStationIDMade       kittui.TextID = "stations.idmade"
	textWhatStationInvite   kittui.TextID = "what.stationinvite"
	textStationTokenFor     kittui.TextID = "stations.tokenfor"
	textStationTokenOnce    kittui.TextID = "stations.tokenonce"
	textStationTokenEnds    kittui.TextID = "stations.tokenends"
	textStationTokenAdmin   kittui.TextID = "stations.tokenadmin"
	textStationInviteFailed kittui.TextID = "stations.invitefailed"
)

func stationPairEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyInvite:          "invite station",
		textTitleStationInvite: "Invite a control station",
		textTitleStationToken:  "Pairing token",

		textFieldStationID:      "Station id",
		textFieldStationExpires: "Valid for",
		textFieldStationAddress: "Address of this host",
		textFieldStationRole:    "Role",
		textHintStationRole: "Read: the station sees status, load, alerts, last backup, open updates and the stacks of this host and changes nothing. " +
			"Propose: it sees the same and may also propose changes, such as updates, a service restart or a restart, update or deploy of a stack, which only an admin on this host can run.",
		textFieldStationKeep: "Keep the backup keys",
		textHintStationKeep: "Yes: the station keeps a copy of the key of every backup target of this host, encrypted so that only the station can read it. " +
			"If this host is lost, the station shows the keys and the backups can be read again. It never gets access to the targets themselves. No: it keeps none.",
		textWhatStationKeepYes: "The station can also keep the keys of the backups of this host, each encrypted so that only the station reads it. A station that pairs without this stays without them.",
		textWhatStationKeepNo:  "The station keeps no key of the backups of this host.",
		textHintStationID:      "The name the station gets here: lower-case letters, digits and dashes, at most 32. Empty makes one.",
		textHintStationExpires: "How long the token works, such as 30m or 1h, at most 24h.",
		textHintStationAddress: "What the station connects to. Empty takes the first global address of this host.",
		textLeadStationInvite: "A token lets one other machine become a control station of this host: it may then ask questions over SSH, as far as the role you choose allows. " +
			"Nothing happens until you confirm with sudo. The token is shown once.",

		textProblemStationID:      "The id has 1 to 32 lower-case letters, digits and dashes.",
		textProblemStationTaken:   "A station with this id exists already.",
		textProblemStationExpires: "Enter a duration of more than 0 and at most 24h, such as 30m or 1h.",

		textAskStationInvite: "Invite a control station (id: %s, role: %s, valid for %s)?",
		textStationIDMade:    "made for you",
		textWhatStationInvite: ("This host makes a single-use key and adds its public half to %s, with an end time that SSH enforces and a command that can only register the permanent key of the station. " +
			"The token with the private half is shown once on the next screen and kept nowhere. The Changes tab takes the invitation back."),
		textStationTokenFor:     "Token for the control station %s",
		textStationTokenOnce:    "It is shown only now and does not appear again. Copy it before closing, then paste it on the other host under Pair with a host or into 'sudo qhost control redeem'.",
		textStationTokenEnds:    "It works once and ends at %s UTC. The station will connect to %s port %d.",
		textStationTokenAdmin:   "In the background: the single-use key is the only thing the token holds that opens this host. It can do one thing, register the permanent key of the station, and SSH refuses it after the end time. The station checks the host key in the token and then swaps the single-use key for its own.",
		textStationInviteFailed: "The invitation was not made",
	}
}

func stationPairGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyInvite:          "Leitstelle einladen",
		textTitleStationInvite: "Leitstelle einladen",
		textTitleStationToken:  "Kopplungs-Token",

		textFieldStationID:      "Kennung",
		textFieldStationExpires: "Gültig für",
		textFieldStationAddress: "Adresse dieses Hosts",
		textFieldStationRole:    "Rolle",
		textHintStationRole: "Lesen: Die Leitstelle sieht Zustand, Auslastung, Alarme, letztes Backup, offene Updates und die Stacks dieses Hosts und ändert nichts. " +
			"Anfragen: Sie sieht dasselbe und darf zusätzlich Änderungen vorschlagen, etwa Updates, den Neustart eines Dienstes oder Neustart, Update oder Deploy eines Stacks, ausführen kann sie nur ein Admin auf diesem Host.",
		textFieldStationKeep: "Backup-Schlüssel verwahren",
		textHintStationKeep: "Ja: Die Leitstelle verwahrt eine Kopie des Schlüssels jedes Backup-Ziels dieses Hosts, so verschlüsselt, dass nur sie sie lesen kann. " +
			"Geht dieser Host verloren, zeigt sie die Schlüssel, und die Backups lassen sich wieder lesen. Zu den Zielen selbst bekommt sie keinen Zugang. Nein: Sie verwahrt keinen.",
		textWhatStationKeepYes: "Die Leitstelle kann außerdem die Schlüssel der Backups dieses Hosts verwahren, jeden so verschlüsselt, dass nur sie ihn liest. Koppelt sie ohne dies, bleibt sie ohne die Schlüssel.",
		textWhatStationKeepNo:  "Die Leitstelle verwahrt keinen Schlüssel der Backups dieses Hosts.",
		textHintStationID:      "Der Name der Leitstelle hier: Kleinbuchstaben, Ziffern und Bindestriche, höchstens 32. Leer erzeugt eine.",
		textHintStationExpires: "Wie lange das Token gilt, etwa 30m oder 1h, höchstens 24h.",
		textHintStationAddress: "Womit sich die Leitstelle verbindet. Leer nimmt die erste globale Adresse dieses Hosts.",
		textLeadStationInvite: "Mit einem Token kann ein anderer Rechner Leitstelle dieses Hosts werden: Er darf dann über SSH Fragen stellen, so weit es die gewählte Rolle erlaubt. " +
			"Erst nach deiner Bestätigung mit sudo passiert etwas. Das Token wird einmal gezeigt.",

		textProblemStationID:      "Die Kennung hat 1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche.",
		textProblemStationTaken:   "Eine Leitstelle mit dieser Kennung gibt es schon.",
		textProblemStationExpires: "Gib eine Dauer von mehr als 0 und höchstens 24h an, etwa 30m oder 1h.",

		textAskStationInvite: "Eine Leitstelle einladen (Kennung: %s, Rolle: %s, gültig für %s)?",
		textStationIDMade:    "wird erzeugt",
		textWhatStationInvite: ("Dieser Host erzeugt einen Einmal-Schlüssel und trägt dessen öffentlichen Teil in %s ein, mit einer Endzeit, die SSH durchsetzt, und einem Befehl, der nur den dauerhaften Schlüssel der Leitstelle anmelden kann. " +
			"Das Token mit dem privaten Teil erscheint einmal auf dem nächsten Bildschirm und wird nirgends gespeichert. Der Reiter Änderungen nimmt die Einladung zurück."),
		textStationTokenFor:     "Token für die Leitstelle %s",
		textStationTokenOnce:    "Es erscheint nur jetzt und nicht wieder. Kopiere es vor dem Schließen und füge es dann auf dem anderen Host unter Mit Host koppeln oder in 'sudo qhost control redeem' ein.",
		textStationTokenEnds:    "Es gilt einmal und endet um %s UTC. Die Leitstelle verbindet sich mit %s, Port %d.",
		textStationTokenAdmin:   "Im Hintergrund: Der Einmal-Schlüssel ist das Einzige im Token, das diesen Host öffnet. Er kann nur eines, den dauerhaften Schlüssel der Leitstelle anmelden, und SSH weist ihn nach der Endzeit ab. Die Leitstelle prüft den Host-Schlüssel im Token und tauscht dann den Einmal-Schlüssel gegen ihren eigenen.",
		textStationInviteFailed: "Die Einladung wurde nicht erstellt",
	}
}
