package tui

import (
	"maps"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of replacing the pinned host key of a folder.
const (
	textKeyRekey                kittui.TextID = "key.rekey"
	textTitleRekey              kittui.TextID = "title.rekey"
	textRekeyLocal              kittui.TextID = "rekey.local"
	textRekeyUnchanged          kittui.TextID = "rekey.unchanged"
	textRekeyWarning            kittui.TextID = "rekey.warning"
	textWhatRekeyProbe          kittui.TextID = "what.rekeyprobe"
	textAskRekeyChanged         kittui.TextID = "ask.rekeychanged"
	textWhatRekeyChanged        kittui.TextID = "what.rekeychanged"
	textAskRekey                kittui.TextID = "ask.rekey"
	textWhatRekey               kittui.TextID = "what.rekey"
	textDetailRekeyPinned       kittui.TextID = "detail.rekeypinned"
	textDetailRekeyPresented    kittui.TextID = "detail.rekeypresented"
	textDetailRekeyBackup       kittui.TextID = "detail.rekeybackup"
	textFieldRekeyFingerprint   kittui.TextID = "field.rekeyfingerprint"
	textHintRekeyFingerprint    kittui.TextID = "hint.rekeyfingerprint"
	textProblemRekeyFingerprint kittui.TextID = "problem.rekeyfingerprint"
	textDoneRekeyed             kittui.TextID = "done.rekeyed"
)

func rekeyEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyRekey:       "host key",
		textTitleRekey:     "Replace host key",
		textRekeyLocal:     "This folder has no remote, so it has no host key to replace.",
		textRekeyUnchanged: "The host key of %s has not changed. There is nothing to replace.",
		textRekeyWarning: "Replace the key only after you verified the presented fingerprint with the operator of the git " +
			"platform. A key you did not expect can mean that someone intercepts the connection.",
		textWhatRekeyProbe:   "Connects to the git server and compares the key it presents with the pinned one. Nothing is stored.",
		textAskRekeyChanged:  "The host key of %s has changed. Replace the pinned key?",
		textWhatRekeyChanged: "Until then every connection to this server is refused. The next step asks you to type the presented fingerprint.",
		textAskRekey:         "Replace the pinned host key of %s with the presented one?",
		textWhatRekey: "Every pinned key of this host is replaced. The old known_hosts file stays next to the new one as a backup. " +
			"To undo it, replace the key again with the two fingerprints swapped.",
		textDetailRekeyPinned:       "pinned fingerprint: %s",
		textDetailRekeyPresented:    "presented fingerprint: %s",
		textDetailRekeyBackup:       "backup: %s",
		textFieldRekeyFingerprint:   "New fingerprint",
		textHintRekeyFingerprint:    "Type the presented fingerprint (SHA256:...) shown before.",
		textProblemRekeyFingerprint: "This is not the presented fingerprint.",
		textDoneRekeyed:             "The pinned host key of %s was replaced.",
	}
}

func rekeyGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyRekey:       "Hostschlüssel",
		textTitleRekey:     "Hostschlüssel ersetzen",
		textRekeyLocal:     "Dieser Ordner hat kein Remote, also keinen Hostschlüssel zum Ersetzen.",
		textRekeyUnchanged: "Der Hostschlüssel von %s hat sich nicht geändert. Es gibt nichts zu ersetzen.",
		textRekeyWarning: "Ersetze den Schlüssel erst, nachdem du den gezeigten Fingerabdruck beim Betreiber der Git-Plattform " +
			"geprüft hast. Ein unerwarteter Schlüssel kann bedeuten, dass jemand die Verbindung abfängt.",
		textWhatRekeyProbe:   "Verbindet sich mit dem Git-Server und vergleicht seinen Schlüssel mit dem angehefteten. Es wird nichts gespeichert.",
		textAskRekeyChanged:  "Der Hostschlüssel von %s hat sich geändert. Den angehefteten Schlüssel ersetzen?",
		textWhatRekeyChanged: "Bis dahin wird jede Verbindung zu diesem Server verweigert. Im nächsten Schritt tippst du den gezeigten Fingerabdruck ein.",
		textAskRekey:         "Den angehefteten Hostschlüssel von %s durch den gezeigten ersetzen?",
		textWhatRekey: "Jeder angeheftete Schlüssel dieses Hosts wird ersetzt. Die alte known_hosts-Datei bleibt als Sicherung neben der neuen. " +
			"Zum Zurücknehmen ersetzt du den Schlüssel erneut mit vertauschten Fingerabdrücken.",
		textDetailRekeyPinned:       "angehefteter Fingerabdruck: %s",
		textDetailRekeyPresented:    "gezeigter Fingerabdruck: %s",
		textDetailRekeyBackup:       "Sicherung: %s",
		textFieldRekeyFingerprint:   "Neuer Fingerabdruck",
		textHintRekeyFingerprint:    "Tippe den vorher gezeigten Fingerabdruck (SHA256:...) ein.",
		textProblemRekeyFingerprint: "Das ist nicht der gezeigte Fingerabdruck.",
		textDoneRekeyed:             "Der angeheftete Hostschlüssel von %s wurde ersetzt.",
	}
}

// folderGitEnglish and folderGitGerman are the texts of the keys that act on the git side of a folder.
func folderGitEnglish() map[kittui.TextID]string {
	m := secureEnglish()
	maps.Copy(m, rekeyEnglish())
	return m
}

func folderGitGerman() map[kittui.TextID]string {
	m := secureGerman()
	maps.Copy(m, rekeyGerman())
	return m
}
