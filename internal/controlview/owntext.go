package controlview

import (
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// OwnTexts replaces the texts of Texts that speak of the station of a host, for the station a person runs on a computer
// qhost does not administer: there is no service, no sudo and no page of the host there.
func OwnTexts(lang i18n.Lang) map[kittui.TextID]string { return tuiparts.Pick(ownTexts, lang) }

var ownTexts = map[kittui.TextID]tuiparts.Pair{
	textCtlReading: {"Reading the hosts ...", "Die Hosts werden gelesen ..."},
	textCtlEmpty: {
		"No host is coupled to this control station yet. Make an invitation on a host under Host > Control stations and paste it here with {new}. If another control station of yours is coupled already, {ctldevice} brings its hosts here.",
		"Noch kein Host ist mit dieser Leitstelle gekoppelt. Erzeuge auf einem Host unter Host > Leitstellen eine Einladung und füge sie hier mit {new} ein. Ist eine andere deiner Leitstellen schon gekoppelt, bringt {ctldevice} deren Hosts hierher.",
	},
	textCtlBackground: {
		"While it is unlocked, this station logs in to each host in the list over SSH every 5 minutes with its own key and asks only fixed read questions: version, load, alerts, last backup, open updates, stacks and the encrypted backup keys it may keep. " +
			"It changes nothing on the hosts by itself: a proposal is sent only when you send one from the view of a host. Press {reload} to ask them now.",
		"Solange sie entsperrt ist, meldet sich diese Leitstelle bei jedem Host der Liste alle 5 Minuten per SSH mit ihrem eigenen Schlüssel an und stellt nur feste Lesefragen: Version, Auslastung, Alarme, letztes Backup, offene Updates, Stacks und die verschlüsselten Backup-Schlüssel, die sie verwahren darf. " +
			"Sie ändert von sich aus nichts auf den Hosts: Ein Vorschlag geht nur raus, wenn du ihn in der Ansicht eines Hosts sendest. Mit {reload} fragst du sie sofort ab.",
	},
	textCtlNoChannel: {"The hosts cannot be read while the control station is locked.", "Die Hosts lassen sich nicht lesen, solange die Leitstelle gesperrt ist."},
	textCtlWhyNoConn: {
		"No connection to the address and port could be made. The host may be off, the address or port may be wrong, or a firewall may block this computer.",
		"Zu Adresse und Port kam keine Verbindung zustande. Der Host kann aus sein, Adresse oder Port können falsch sein, oder eine Firewall sperrt diesen Rechner.",
	},
	textCtlWhyHostKey: {
		"The host key the host showed is not the one saved when it was paired. Nothing was sent: the connection ended before this station logged in. " +
			"The host may have been reinstalled, or someone sits in between.",
		"Der Host-Key, den der Host gezeigt hat, ist nicht der, der beim Koppeln gespeichert wurde. Es wurde nichts gesendet: Die Verbindung endete, bevor sich diese Leitstelle angemeldet hat. " +
			"Der Host kann neu installiert worden sein, oder jemand sitzt dazwischen.",
	},
	textCtlWhyReject: {
		"The host did not accept the key of this control station. It has removed its access, or the pairing is gone on its side.",
		"Der Host hat den Schlüssel dieser Leitstelle nicht angenommen. Er hat ihren Zugang entfernt, oder die Kopplung ist auf seiner Seite weg.",
	},
	textCtlWhyOther: {"The cause is one this version of Qatlas Host does not know: %s.", "Die Ursache ist eine, die diese Version von Qatlas Host nicht kennt: %s."},
	textCtlNextNoConn: {
		"Check that the host runs and that its SSH port is open to this computer, then press {reload}.",
		"Prüfe, ob der Host läuft und sein SSH-Port für diesen Rechner offen ist, und drücke dann {reload}.",
	},
	textCtlNextHostKey: {
		"Find out why the key changed. If you trust the change, pair the host again with {new}. If not, do not use the host until you know.",
		"Finde heraus, warum sich der Schlüssel geändert hat. Traust du der Änderung, koppele den Host mit {new} neu. Wenn nicht, nutze den Host nicht, bis du es weißt.",
	},
	textCtlNextReject: {
		"Ask the admin of the host to invite this control station again, then pair again with {new}.",
		"Bitte den Admin des Hosts, diese Leitstelle neu einzuladen, und koppele dann mit {new} neu.",
	},

	textCtlPropRead: {
		"This station has the role read on the host, so it can only look. To propose changes, an administrator of that host removes this station " +
			"under Host > Control stations there and invites it again with the role propose. Then pair again here with {new}.",
		"Diese Leitstelle hat auf dem Host die Rolle lesen und kann nur ansehen. Um Änderungen vorzuschlagen, entfernt ein Admin jenes Hosts diese Leitstelle " +
			"dort unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein. Koppele dann hier mit {new} neu.",
	},
	textCtlPropNoChannel: {"The proposals cannot be read while the control station is locked.", "Die Vorschläge lassen sich nicht lesen, solange die Leitstelle gesperrt ist."},
	textCtlPropOther:     {"The answer was: %s", "Die Antwort war: %s"},
	textCtlWhyAreaOff:    {"The control station is locked.", "Die Leitstelle ist gesperrt."},
	textCtlWhyNotCoupled: {"This station is not coupled to that host any more.", "Diese Leitstelle ist mit jenem Host nicht mehr gekoppelt."},
	textCtlWhyRejected:   {"The host does not accept the key of this station any more.", "Der Host nimmt den Schlüssel dieser Leitstelle nicht mehr an."},
	textCtlNextAreaOn:    {"Unlock it, then try again.", "Entsperre sie und versuche es dann noch einmal."},
	textCtlNextRole: {
		"An administrator of that host removes this station under Host > Control stations there and invites it again with the role propose. Then pair again here with {new}.",
		"Ein Admin jenes Hosts entfernt diese Leitstelle dort unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein. Koppele dann hier mit {new} neu.",
	},
	textCtlNextCheckHost: {
		"Check that the host is on and that this computer reaches its SSH port, then try again.",
		"Prüfe, ob der Host an ist und dieser Rechner seinen SSH-Port erreicht, und versuche es dann noch einmal.",
	},
	textCtlNextCouple: {
		"An administrator of that host invites this station again. Then pair again here with {new}.",
		"Ein Admin jenes Hosts lädt diese Leitstelle neu ein. Koppele dann hier mit {new} neu.",
	},
	textCtlNextKey: {
		"Check that host before you trust it. If its key changed on purpose, pair again here with {new}.",
		"Prüfe jenen Host, bevor du ihm traust. Hat sich sein Schlüssel mit Absicht geändert, koppele hier mit {new} neu.",
	},

	textLeadStationPair: {
		"Paste the token that the host made. It stays hidden and is never stored. Nothing is sent until you confirm.",
		"Füge das Token ein, das der Host erzeugt hat. Es bleibt verdeckt und wird nie gespeichert. Erst nach deiner Bestätigung wird etwas gesendet.",
	},
	textStationPairedKeep:   {"This station keeps the backup keys of the host.", "Diese Leitstelle verwahrt die Backup-Schlüssel des Hosts."},
	textStationPairedNoKeep: {"This station keeps no backup keys of the host.", "Diese Leitstelle verwahrt keine Backup-Schlüssel des Hosts."},
	textLeadCtlDevRole: {
		"Compare the name and the key with what the new device shows itself. Next this control station asks its hosts how the device stands there. Nothing is proposed before you confirm.",
		"Vergleiche Namen und Schlüssel mit dem, was das neue Gerät selbst zeigt. Als Nächstes fragt diese Leitstelle ihre Hosts, wie das Gerät dort steht. Vorgeschlagen wird erst, wenn du bestätigst.",
	},
	textCtlDevNextTokenHere: {
		"To couple it anyway, an administrator of the host makes a token there under Host > Control stations, and you pair here with it with {new}.",
		"Um ihn trotzdem zu koppeln, erzeugt ein Admin des Hosts dort unter Host > Leitstellen ein Token, und du koppelst hier mit {new} damit.",
	},
	textStationPairedAs: {
		"The host knows this computer as the control station %s, role %s.",
		"Der Host kennt diesen Rechner als Leitstelle %s mit der Rolle %s.",
	},
	textWhatStationPair: {
		"This station connects over SSH with the single-use key of the token and accepts only a host with exactly the key above, otherwise it stops before it sends anything. " +
			"It then sends the public half of its own permanent key and a second public key that only the backup keys are encrypted to. Both are made on first use and lie in the vault. The token works once and is not kept.",
		"Diese Leitstelle verbindet sich per SSH mit dem Einmal-Schlüssel des Tokens und nimmt nur einen Host mit genau dem Schlüssel oben an, sonst bricht sie ab, bevor sie etwas sendet. " +
			"Dann sendet sie den öffentlichen Teil ihres eigenen dauerhaften Schlüssels und einen zweiten öffentlichen Schlüssel, mit dem nur die Backup-Schlüssel verschlüsselt werden. Beide entstehen beim ersten Mal und liegen im Tresor. Das Token gilt einmal und wird nicht verwahrt.",
	},

	textAskStationRekey: {"Replace the key of this control station on every coupled host?", "Den Schlüssel dieser Leitstelle auf jedem gekoppelten Host ersetzen?"},
	textWhatStationRekey: {
		"This station makes a new key and saves it first, keeping the old one. Then it logs in to each coupled host with the old key, checks the host key against the pairing and sends the public half of the new key, nothing else. " +
			"The host replaces the old key with the new one, and this station confirms it by logging in with the new key. A host that cannot be reached keeps the old key, which still works there, until its next contact or the next replacement. " +
			"No new token is needed. This can take several minutes if a host hangs.",
		"Diese Leitstelle erzeugt einen neuen Schlüssel und speichert ihn zuerst, den alten behält sie. Dann meldet sie sich bei jedem gekoppelten Host mit dem alten Schlüssel an, prüft den Host-Schlüssel gegen die Kopplung und sendet den öffentlichen Teil des neuen Schlüssels, sonst nichts. " +
			"Der Host ersetzt den alten Schlüssel durch den neuen, und diese Leitstelle bestätigt es, indem sie sich mit dem neuen Schlüssel anmeldet. Ein Host, der nicht erreichbar ist, behält den alten Schlüssel, der dort weiter gilt, bis zum nächsten Kontakt oder zum nächsten Tausch. " +
			"Ein neues Token ist nicht nötig. Hängt ein Host, kann das mehrere Minuten dauern.",
	},
	textStationRekeyOpen: {"%d hosts still accept only the older key, which this station keeps for them:", "%d Hosts nehmen noch nur den älteren Schlüssel an, den diese Leitstelle für sie behält:"},
	textRkWhyReject:      {"The host accepts no key of this station any more: its access was removed there.", "Der Host nimmt keinen Schlüssel dieser Leitstelle mehr an: Der Zugang wurde dort entfernt."},
	textRkWhyUnclear: {
		"The new key was sent without a clear answer, so the host holds the old or the new one. This station keeps both and finds out at the next contact.",
		"Der neue Schlüssel wurde ohne klare Antwort gesendet, der Host hat also den alten oder den neuen. Diese Leitstelle behält beide und klärt es beim nächsten Kontakt.",
	},
	textRkWhyNotSaved:  {"The vault of this station could not be written, so nothing was sent.", "Der Tresor dieser Leitstelle konnte nicht geschrieben werden, darum wurde nichts gesendet."},
	textRkNextAgain:    {"It is moved at its next contact, or by the next replacement of the key.", "Er wird beim nächsten Kontakt nachgezogen oder beim nächsten Tausch des Schlüssels."},
	textRkNextNotSaved: {"Check that the disk has room, then replace the key again.", "Prüfe, ob auf der Platte Platz ist, und ersetze den Schlüssel dann erneut."},
	textCtlSwapList: {
		"Key swap open: a host still accepts only an older key of this control station. It is moved at its next contact, or by the next replacement of the key.",
		"Schlüsseltausch offen: Ein Host nimmt noch nur einen älteren Schlüssel dieser Leitstelle an. Er wird beim nächsten Kontakt nachgezogen oder beim nächsten Tausch des Schlüssels.",
	},
	textCtlSwapNote: {
		"This host still accepts only an older key of this control station. It is moved at its next contact, or by the next replacement of the key.",
		"Dieser Host nimmt noch nur einen älteren Schlüssel dieser Leitstelle an. Er wird beim nächsten Kontakt nachgezogen oder beim nächsten Tausch des Schlüssels.",
	},

	textWhatCtlShowKeys: {
		"The keys are decrypted with the own key of this station for the backup keys and shown here in plain text, also when the host cannot be reached. " +
			"They are written to no file or log, and nothing is changed.",
		"Die Schlüssel werden mit dem eigenen Schlüssel dieser Leitstelle für die Backup-Schlüssel entschlüsselt und hier im Klartext gezeigt, auch wenn der Host nicht erreichbar ist. " +
			"Sie werden in keine Datei und kein Protokoll geschrieben, und nichts wird verändert.",
	},
	textCtlNextRelayDenied: {
		"Check that your user may use the client of qrelay on this computer and has the right to the service, then press {reload}.",
		"Prüfe, ob dein Benutzer den Client von qrelay auf diesem Rechner nutzen darf und das Recht auf den Dienst hat, und drücke dann {reload}.",
	},
	tuiparts.ExplainID(ActCtlShowKeys): {
		"Shows the backup keys this station keeps of the coupled host in plain text, after you confirm, also when the host cannot be reached.",
		"Zeigt die Backup-Schlüssel, die diese Leitstelle vom gekoppelten Host verwahrt, im Klartext, nachdem du bestätigt hast, auch wenn der Host nicht erreichbar ist.",
	},
	tuiparts.ExplainID(ActCtlRoute): {
		"Sets how this station reaches the marked host: directly at its address, over qrelay or both, or takes the way over qrelay away, after you confirm. Nothing is sent to the host.",
		"Legt fest, wie diese Leitstelle den markierten Host erreicht: direkt unter seiner Adresse, über qrelay oder beides, oder entfernt den Weg über qrelay, nachdem du bestätigt hast. Es wird nichts an den Host gesendet.",
	},
}
