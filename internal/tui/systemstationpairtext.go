package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of pairing on Host > Control stations: the token an invitation makes and the form that redeems it.
const (
	textKeyInvite kittui.TextID = "key.stationinvite"
	textKeyPair   kittui.TextID = "key.stationpair"

	textTitleStationInvite kittui.TextID = "title.stationinvite"
	textTitleStationPair   kittui.TextID = "title.stationpair"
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
	textStationPairedKeep   kittui.TextID = "stations.pairedkeep"
	textStationPairedNoKeep kittui.TextID = "stations.pairednokeep"
	textFieldStationToken   kittui.TextID = "field.stationtoken"
	textHintStationID       kittui.TextID = "hint.stationid"
	textHintStationExpires  kittui.TextID = "hint.stationexpires"
	textHintStationAddress  kittui.TextID = "hint.stationaddress"
	textHintStationToken    kittui.TextID = "hint.stationtoken"
	textLeadStationInvite   kittui.TextID = "lead.stationinvite"
	textLeadStationPair     kittui.TextID = "lead.stationpair"

	textProblemStationID      kittui.TextID = "problem.stationid"
	textProblemStationTaken   kittui.TextID = "problem.stationtaken"
	textProblemStationExpires kittui.TextID = "problem.stationexpires"
	textProblemStationToken   kittui.TextID = "problem.stationtoken"
	textProblemStationEnded   kittui.TextID = "problem.stationended"

	textAskStationInvite    kittui.TextID = "ask.stationinvite"
	textStationIDMade       kittui.TextID = "stations.idmade"
	textWhatStationInvite   kittui.TextID = "what.stationinvite"
	textStationTokenFor     kittui.TextID = "stations.tokenfor"
	textStationTokenOnce    kittui.TextID = "stations.tokenonce"
	textStationTokenEnds    kittui.TextID = "stations.tokenends"
	textStationTokenAdmin   kittui.TextID = "stations.tokenadmin"
	textStationInviteFailed kittui.TextID = "stations.invitefailed"

	textAskStationPair    kittui.TextID = "ask.stationpair"
	textStationPairHost   kittui.TextID = "stations.pairhost"
	textStationPairEnds   kittui.TextID = "stations.pairends"
	textWhatStationPair   kittui.TextID = "what.stationpair"
	textStationPaired     kittui.TextID = "stations.paired"
	textStationPairedAs   kittui.TextID = "stations.pairedas"
	textStationPairedKey  kittui.TextID = "stations.pairedkey"
	textStationPairedNote kittui.TextID = "stations.pairednote"
	textStationPairFailed kittui.TextID = "stations.pairfailed"
)

func stationPairEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyInvite:          "invite station",
		textKeyPair:            "pair with a host",
		textTitleStationInvite: "Invite a control station",
		textTitleStationPair:   "Pair with a host",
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
		textWhatStationKeepYes:  "The station can also keep the keys of the backups of this host, each encrypted so that only the station reads it. A station that pairs without this stays without them.",
		textWhatStationKeepNo:   "The station keeps no key of the backups of this host.",
		textStationPairedKeep:   "This host keeps the backup keys of the other host.",
		textStationPairedNoKeep: "This host keeps no backup keys of the other host.",
		textFieldStationToken:   "Token",
		textHintStationID:       "The name the station gets here: lower-case letters, digits and dashes, at most 32. Empty makes one.",
		textHintStationExpires:  "How long the token works, such as 30m or 1h, at most 24h.",
		textHintStationAddress:  "What the station connects to. Empty takes the first global address of this host.",
		textHintStationToken:    "The whole line that starts with qhost-pair-.",
		textLeadStationInvite: "A token lets one other machine become a control station of this host: it may then ask questions over SSH, as far as the role you choose allows. " +
			"Nothing happens until you confirm with sudo. The token is shown once.",
		textLeadStationPair: "Paste the token that the other host made. It stays hidden, is never stored and never part of a command line. " +
			"Nothing is sent until you confirm with sudo.",

		textProblemStationID:      "The id has 1 to 32 lower-case letters, digits and dashes.",
		textProblemStationTaken:   "A station with this id exists already.",
		textProblemStationExpires: "Enter a duration of more than 0 and at most 24h, such as 30m or 1h.",
		textProblemStationToken:   "This is no pairing token. Copy the whole line from the other host.",
		textProblemStationEnded:   "This token has ended. Make a new one on the other host.",

		textAskStationInvite: "Invite a control station (id: %s, role: %s, valid for %s)?",
		textStationIDMade:    "made for you",
		textWhatStationInvite: ("This host makes a single-use key and adds its public half to %s, with an end time that SSH enforces and a command that can only register the permanent key of the station. " +
			"The token with the private half is shown once on the next screen and kept nowhere. The Changes tab takes the invitation back."),
		textStationTokenFor:     "Token for the control station %s",
		textStationTokenOnce:    "It is shown only now and does not appear again. Copy it before closing, then paste it on the other host under Pair with a host or into 'sudo qhost control redeem'.",
		textStationTokenEnds:    "It works once and ends at %s UTC. The station will connect to %s port %d.",
		textStationTokenAdmin:   "In the background: the single-use key is the only thing the token holds that opens this host. It can do one thing, register the permanent key of the station, and SSH refuses it after the end time. The station checks the host key in the token and then swaps the single-use key for its own.",
		textStationInviteFailed: "The invitation was not made",

		textAskStationPair:  "Pair with the host at %s, port %d, as its control station %s?",
		textStationPairHost: "Expected host key: %s %s",
		textStationPairEnds: "The token ends at %s UTC.",
		textWhatStationPair: "This host connects over SSH with the single-use key of the token and accepts only a host with exactly the key above, otherwise it stops before it sends anything. " +
			"It then sends the public half of its own permanent key, made on first use, and a second public key that only the backup keys are encrypted to, made on first use as well. It keeps the address, port, host key, id and role if the other host accepts it. No secret is kept. The token works once.",
		textStationPaired:     "Paired with %s, port %d",
		textStationPairedAs:   "The other host knows this one as the control station %s, role %s.",
		textStationPairedKey:  "Host key checked: %s %s",
		textStationPairedNote: "The token does not work any more.",
		textStationPairFailed: "Pairing did not work",
	}
}

func stationPairGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyInvite:          "Leitstelle einladen",
		textKeyPair:            "mit Host koppeln",
		textTitleStationInvite: "Leitstelle einladen",
		textTitleStationPair:   "Mit einem Host koppeln",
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
		textWhatStationKeepYes:  "Die Leitstelle kann außerdem die Schlüssel der Backups dieses Hosts verwahren, jeden so verschlüsselt, dass nur sie ihn liest. Koppelt sie ohne dies, bleibt sie ohne die Schlüssel.",
		textWhatStationKeepNo:   "Die Leitstelle verwahrt keinen Schlüssel der Backups dieses Hosts.",
		textStationPairedKeep:   "Dieser Host verwahrt die Backup-Schlüssel des anderen Hosts.",
		textStationPairedNoKeep: "Dieser Host verwahrt keine Backup-Schlüssel des anderen Hosts.",
		textFieldStationToken:   "Token",
		textHintStationID:       "Der Name der Leitstelle hier: Kleinbuchstaben, Ziffern und Bindestriche, höchstens 32. Leer erzeugt eine.",
		textHintStationExpires:  "Wie lange das Token gilt, etwa 30m oder 1h, höchstens 24h.",
		textHintStationAddress:  "Womit sich die Leitstelle verbindet. Leer nimmt die erste globale Adresse dieses Hosts.",
		textHintStationToken:    "Die ganze Zeile, die mit qhost-pair- beginnt.",
		textLeadStationInvite: "Mit einem Token kann ein anderer Rechner Leitstelle dieses Hosts werden: Er darf dann über SSH Fragen stellen, so weit es die gewählte Rolle erlaubt. " +
			"Erst nach deiner Bestätigung mit sudo passiert etwas. Das Token wird einmal gezeigt.",
		textLeadStationPair: "Füge das Token ein, das der andere Host erzeugt hat. Es bleibt verdeckt, wird nie gespeichert und steht nie in einer Befehlszeile. " +
			"Erst nach deiner Bestätigung mit sudo wird etwas gesendet.",

		textProblemStationID:      "Die Kennung hat 1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche.",
		textProblemStationTaken:   "Eine Leitstelle mit dieser Kennung gibt es schon.",
		textProblemStationExpires: "Gib eine Dauer von mehr als 0 und höchstens 24h an, etwa 30m oder 1h.",
		textProblemStationToken:   "Das ist kein Kopplungs-Token. Kopiere die ganze Zeile vom anderen Host.",
		textProblemStationEnded:   "Dieses Token ist abgelaufen. Erzeuge auf dem anderen Host ein neues.",

		textAskStationInvite: "Eine Leitstelle einladen (Kennung: %s, Rolle: %s, gültig für %s)?",
		textStationIDMade:    "wird erzeugt",
		textWhatStationInvite: ("Dieser Host erzeugt einen Einmal-Schlüssel und trägt dessen öffentlichen Teil in %s ein, mit einer Endzeit, die SSH durchsetzt, und einem Befehl, der nur den dauerhaften Schlüssel der Leitstelle anmelden kann. " +
			"Das Token mit dem privaten Teil erscheint einmal auf dem nächsten Bildschirm und wird nirgends gespeichert. Der Reiter Änderungen nimmt die Einladung zurück."),
		textStationTokenFor:     "Token für die Leitstelle %s",
		textStationTokenOnce:    "Es erscheint nur jetzt und nicht wieder. Kopiere es vor dem Schließen und füge es dann auf dem anderen Host unter Mit Host koppeln oder in 'sudo qhost control redeem' ein.",
		textStationTokenEnds:    "Es gilt einmal und endet um %s UTC. Die Leitstelle verbindet sich mit %s, Port %d.",
		textStationTokenAdmin:   "Im Hintergrund: Der Einmal-Schlüssel ist das Einzige im Token, das diesen Host öffnet. Er kann nur eines, den dauerhaften Schlüssel der Leitstelle anmelden, und SSH weist ihn nach der Endzeit ab. Die Leitstelle prüft den Host-Schlüssel im Token und tauscht dann den Einmal-Schlüssel gegen ihren eigenen.",
		textStationInviteFailed: "Die Einladung wurde nicht erstellt",

		textAskStationPair:  "Mit dem Host unter %s, Port %d, als seine Leitstelle %s koppeln?",
		textStationPairHost: "Erwarteter Host-Schlüssel: %s %s",
		textStationPairEnds: "Das Token endet um %s UTC.",
		textWhatStationPair: "Dieser Host verbindet sich per SSH mit dem Einmal-Schlüssel des Tokens und nimmt nur einen Host mit genau dem Schlüssel oben an, sonst bricht er ab, bevor er etwas sendet. " +
			"Dann sendet er den öffentlichen Teil seines eigenen dauerhaften Schlüssels und einen zweiten öffentlichen Schlüssel, mit dem nur die Backup-Schlüssel verschlüsselt werden. Beide entstehen beim ersten Mal. Er behält Adresse, Port, Host-Schlüssel, Kennung und Rolle, wenn der andere Host ihn annimmt. Es bleibt kein Geheimnis zurück. Das Token gilt einmal.",
		textStationPaired:     "Gekoppelt mit %s, Port %d",
		textStationPairedAs:   "Der andere Host kennt diesen als Leitstelle %s mit der Rolle %s.",
		textStationPairedKey:  "Geprüfter Host-Schlüssel: %s %s",
		textStationPairedNote: "Das Token gilt nicht mehr.",
		textStationPairFailed: "Das Koppeln hat nicht geklappt",
	}
}
