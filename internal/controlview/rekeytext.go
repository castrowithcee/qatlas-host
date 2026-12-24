package controlview

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of replacing the key of this host as a control station, and of the mark of a host that still holds an
// older key.
const (
	TextKeyRekey kittui.TextID = "key.stationrekey"

	textAskStationRekey    kittui.TextID = "ask.stationrekey"
	textWhatStationRekey   kittui.TextID = "what.stationrekey"
	textStationRekeyLost   kittui.TextID = "stations.rekeylost"
	textStationRekeyFailed kittui.TextID = "stations.rekeyfailed"
	textStationRekeyTitle  kittui.TextID = "stations.rekeytitle"
	textStationRekeyDone   kittui.TextID = "stations.rekeydone"
	textStationRekeyOpen   kittui.TextID = "stations.rekeyopen"
	textStationRekeyHost   kittui.TextID = "stations.rekeyhost"
	textStationRekeyNone   kittui.TextID = "stations.rekeynone"

	textStationRekeyNoneNote kittui.TextID = "stations.rekeynonenote"

	textRkWhyNoConn    kittui.TextID = "rekey.why.noconnection"
	textRkWhyTimeout   kittui.TextID = "rekey.why.timeout"
	textRkWhyInvalid   kittui.TextID = "rekey.why.invalid"
	textRkWhyHostKey   kittui.TextID = "rekey.why.hostkey"
	textRkWhyReject    kittui.TextID = "rekey.why.reject"
	textRkWhyUnclear   kittui.TextID = "rekey.why.unclear"
	textRkWhyNotSaved  kittui.TextID = "rekey.why.notsaved"
	textRkWhyRefused   kittui.TextID = "rekey.why.refused"
	textRkWhyOther     kittui.TextID = "rekey.why.other"
	textRkWhyWaiting   kittui.TextID = "rekey.why.waiting"
	textRkNextWaiting  kittui.TextID = "rekey.next.waiting"
	textRkNextAgain    kittui.TextID = "rekey.next.again"
	textRkNextHostKey  kittui.TextID = "rekey.next.hostkey"
	textRkNextCouple   kittui.TextID = "rekey.next.couple"
	textRkNextNotSaved kittui.TextID = "rekey.next.notsaved"
	textRkNextRefused  kittui.TextID = "rekey.next.refused"
	textRkNextOld      kittui.TextID = "rekey.next.old"
	textRkNextRemove   kittui.TextID = "rekey.next.remove"

	textColCtlKeySwap kittui.TextID = "control.col.keyswap"
	textCtlSwapOpen   kittui.TextID = "control.swap.open"
	textCtlFKeySwap   kittui.TextID = "control.f.keyswap"
	textCtlSwapNote   kittui.TextID = "control.swap.note"
	textCtlSwapList   kittui.TextID = "control.swap.list"
)

func rekeyEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		TextKeyRekey: "replace key",

		textAskStationRekey: "Replace the key of this host as a control station on every coupled host?",
		textWhatStationRekey: "This host makes a new key and saves it first, keeping the old one. Then it logs in to each coupled host with the old key over the usual connection, " +
			"checks the host key against the pairing and sends the public half of the new key, nothing else. The host replaces the old key with the new one in the line of this station, " +
			"and this host confirms it by logging in with the new key. A host that cannot be reached keeps the old key, which still works there, until it is moved at its next contact " +
			"while the purpose area control is on, or by the next replacement. No new token is needed. This can take several minutes if a host hangs.",
		textStationRekeyLost: "If the key is lost or may be in other hands, replacing it does not help, because whoever holds the old key could replace it too. " +
			"Then remove this control station on every coupled host and pair again with a new token from each.",
		textStationRekeyFailed:   "The key was not replaced",
		textStationRekeyTitle:    "Key replaced",
		textStationRekeyDone:     "The new key is on %d of %d coupled hosts.",
		textStationRekeyOpen:     "%d hosts still accept only the older key, which this host keeps for them:",
		textStationRekeyHost:     "%s (station %s): %s",
		textStationRekeyNone:     "No host is coupled",
		textStationRekeyNoneNote: "There was no host to move to the new key. Hosts you pair later use the current key.",

		textRkWhyNoConn:    "No connection to the host.",
		textRkWhyTimeout:   "The host did not answer in time.",
		textRkWhyInvalid:   "The host sent no valid answer.",
		textRkWhyHostKey:   "The host key is not the one of the pairing, so nothing was sent.",
		textRkWhyReject:    "The host accepts no key of this host any more: its access was removed there.",
		textRkWhyUnclear:   "The new key was sent without a clear answer, so the host holds the old or the new one. This host keeps both and finds out at the next contact.",
		textRkWhyNotSaved:  "This host could not keep its state, so nothing was sent.",
		textRkWhyRefused:   "The host refused the swap.",
		textRkWhyOther:     "Unknown cause: %s.",
		textRkWhyWaiting:   "The host has not admitted this control station yet, so it was not asked. The proposal there names the older key, which this host keeps.",
		textRkNextWaiting:  "It is moved to the new key after an administrator of the host admitted this control station.",
		textRkNextAgain:    "It is moved at its next contact while the purpose area control is on, or by the next replacement of the key.",
		textRkNextHostKey:  "Check that host before you trust it. If its key changed on purpose, pair again with a new token from it.",
		textRkNextCouple:   "Pair again with a new token from that host.",
		textRkNextNotSaved: "Read the cause with 'journalctl -u qhost', then replace the key again.",
		textRkNextRefused:  "The action log of the host names the cause. It is moved at the next contact or by the next replacement of the key.",
		textRkNextOld:      "The host runs a version of Qatlas Host without the swap. Update Qatlas Host there, then replace the key again.",
		textRkNextRemove:   "The key file there holds the line of this station more than once or in another form. An administrator of that host removes the station, then you pair again with a new token.",

		textColCtlKeySwap: "Key swap",
		textCtlSwapOpen:   "open",
		textCtlFKeySwap:   "Key swap",
		textCtlSwapList: "Key swap open: a host still accepts only an older key of this control station. It is moved at its next contact while the purpose area control is on, " +
			"or by the next replacement of the key under Host > Control stations.",
		textCtlSwapNote: "This host still accepts only an older key of this control station. It is moved at its next contact while the purpose area control is on, " +
			"or by the next replacement of the key under Host > Control stations.",
	}
}

func rekeyGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		TextKeyRekey: "Schlüssel ersetzen",

		textAskStationRekey: "Den Schlüssel dieses Hosts als Leitstelle auf jedem gekoppelten Host ersetzen?",
		textWhatStationRekey: "Dieser Host erzeugt einen neuen Schlüssel und speichert ihn zuerst, den alten behält er. Dann meldet er sich bei jedem gekoppelten Host mit dem alten Schlüssel über die gewohnte Verbindung an, " +
			"prüft den Host-Schlüssel gegen die Kopplung und sendet den öffentlichen Teil des neuen Schlüssels, sonst nichts. Der Host ersetzt in der Zeile dieser Leitstelle den alten Schlüssel durch den neuen, " +
			"und dieser Host bestätigt es, indem er sich mit dem neuen Schlüssel anmeldet. Ein Host, der nicht erreichbar ist, behält den alten Schlüssel, der dort weiter gilt, bis er beim nächsten Kontakt nachgezogen wird, " +
			"solange der Zweckbereich Leitstelle an ist, oder beim nächsten Tausch. Ein neues Token ist nicht nötig. Hängt ein Host, kann das mehrere Minuten dauern.",
		textStationRekeyLost: "Bei Verlust des Schlüssels oder Verdacht auf fremde Hände hilft der Tausch nicht, denn wer den alten Schlüssel hat, könnte ihn ebenfalls tauschen. " +
			"Entferne dann diese Leitstelle auf jedem gekoppelten Host und koppele jeden mit einem neuen Token neu.",
		textStationRekeyFailed:   "Der Schlüssel wurde nicht ersetzt",
		textStationRekeyTitle:    "Schlüssel ersetzt",
		textStationRekeyDone:     "Der neue Schlüssel ist auf %d von %d gekoppelten Hosts.",
		textStationRekeyOpen:     "%d Hosts nehmen noch nur den älteren Schlüssel an, den dieser Host für sie behält:",
		textStationRekeyHost:     "%s (Leitstelle %s): %s",
		textStationRekeyNone:     "Kein Host gekoppelt",
		textStationRekeyNoneNote: "Es gab keinen Host, der auf den neuen Schlüssel umzustellen war. Hosts, die du später koppelst, nutzen den aktuellen Schlüssel.",

		textRkWhyNoConn:    "Keine Verbindung zum Host.",
		textRkWhyTimeout:   "Der Host hat nicht rechtzeitig geantwortet.",
		textRkWhyInvalid:   "Der Host hat keine gültige Antwort gesendet.",
		textRkWhyHostKey:   "Der Host-Schlüssel ist nicht der aus der Kopplung, darum wurde nichts gesendet.",
		textRkWhyReject:    "Der Host nimmt keinen Schlüssel dieses Hosts mehr an: Der Zugang wurde dort entfernt.",
		textRkWhyUnclear:   "Der neue Schlüssel wurde ohne klare Antwort gesendet, der Host hat also den alten oder den neuen. Dieser Host behält beide und klärt es beim nächsten Kontakt.",
		textRkWhyNotSaved:  "Dieser Host konnte seinen Zustand nicht speichern, darum wurde nichts gesendet.",
		textRkWhyRefused:   "Der Host hat den Tausch abgelehnt.",
		textRkWhyOther:     "Unbekannte Ursache: %s.",
		textRkWhyWaiting:   "Der Host hat diese Leitstelle noch nicht zugelassen und wurde nicht gefragt. Der Vorschlag dort nennt den älteren Schlüssel, den dieser Host behält.",
		textRkNextWaiting:  "Er bekommt den neuen Schlüssel, nachdem ein Admin des Hosts diese Leitstelle zugelassen hat.",
		textRkNextAgain:    "Er wird beim nächsten Kontakt nachgezogen, solange der Zweckbereich Leitstelle an ist, oder beim nächsten Tausch des Schlüssels.",
		textRkNextHostKey:  "Prüfe diesen Host, bevor du ihm traust. Hat sich sein Schlüssel mit Absicht geändert, koppele mit einem neuen Token von ihm neu.",
		textRkNextCouple:   "Koppele mit einem neuen Token von diesem Host neu.",
		textRkNextNotSaved: "Lies die Ursache mit 'journalctl -u qhost' und ersetze den Schlüssel dann erneut.",
		textRkNextRefused:  "Das Aktionslog des Hosts nennt die Ursache. Er wird beim nächsten Kontakt oder beim nächsten Tausch des Schlüssels nachgezogen.",
		textRkNextOld:      "Der Host läuft mit einer Version von Qatlas Host ohne den Tausch. Aktualisiere Qatlas Host dort und ersetze den Schlüssel dann erneut.",
		textRkNextRemove:   "Die Schlüsseldatei dort enthält die Zeile dieser Leitstelle mehrfach oder in anderer Form. Ein Admin dieses Hosts entfernt die Leitstelle, danach koppelst du mit einem neuen Token neu.",

		textColCtlKeySwap: "Schlüsseltausch",
		textCtlSwapOpen:   "offen",
		textCtlFKeySwap:   "Schlüsseltausch",
		textCtlSwapList: "Schlüsseltausch offen: Ein Host nimmt noch nur einen älteren Schlüssel dieser Leitstelle an. Er wird beim nächsten Kontakt nachgezogen, solange der Zweckbereich Leitstelle an ist, " +
			"oder beim nächsten Tausch des Schlüssels unter Host > Leitstellen.",
		textCtlSwapNote: "Dieser Host nimmt noch nur einen älteren Schlüssel dieser Leitstelle an. Er wird beim nächsten Kontakt nachgezogen, solange der Zweckbereich Leitstelle an ist, " +
			"oder beim nächsten Tausch des Schlüssels unter Host > Leitstellen.",
	}
}
