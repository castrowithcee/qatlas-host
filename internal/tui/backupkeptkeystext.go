package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the kept backup keys: the column and the hint on the Backups targets page, and the panel and the
// action in the view of a coupled host in Control.
const (
	textColBkKept         kittui.TextID = "bk.colkept"
	textBkKept            kittui.TextID = "bk.kept"
	textBkKeptOpen        kittui.TextID = "bk.keptopen"
	textBkKeptSome        kittui.TextID = "bk.keptsome"
	textBkKeptNone        kittui.TextID = "bk.keptnone"
	textBkKeepKeysHint    kittui.TextID = "bk.keepkeyshint"
	textBkKeepKeysNothing kittui.TextID = "bk.keepkeysnothing"
	textKeyBkKeepKeys     kittui.TextID = "key.bkkeepkeys"
	textAskBkKeepKeys     kittui.TextID = "bk.askkeepkeys"
	textWhatBkKeepKeys    kittui.TextID = "bk.whatkeepkeys"

	textCtlPanelBackupKeys kittui.TextID = "control.panel.backupkeys"
	textCtlKeysOff         kittui.TextID = "control.keysoff"
	textCtlKeysOffNote     kittui.TextID = "control.keysoffnote"
	textCtlKeysNoTargets   kittui.TextID = "control.keysnotargets"
	textCtlKeysKept        kittui.TextID = "control.keyskept"
	textCtlKeysOpen        kittui.TextID = "control.keysopen"
	textCtlKeysOpenNote    kittui.TextID = "control.keysopennote"
	textCtlKeysOld         kittui.TextID = "control.keysold"
	textCtlKeysNoAnswer    kittui.TextID = "control.keysold.noanswer"
	textKeyCtlShowKeys     kittui.TextID = "key.ctlshowkeys"
	textTitleCtlShowKeys   kittui.TextID = "title.ctlshowkeys"
	textAskCtlShowKeys     kittui.TextID = "control.askshowkeys"
	textWhatCtlShowKeys    kittui.TextID = "control.whatshowkeys"
	textTitleCtlKeysShown  kittui.TextID = "title.ctlkeysshown"
	textCtlKeysShownFor    kittui.TextID = "control.keysshownfor"
	textCtlKeysShownNote   kittui.TextID = "control.keysshownnote"
	textCtlKeysShownNone   kittui.TextID = "control.keysshownnone"
	textCtlKeysShownLine   kittui.TextID = "control.keysshownline"
	textCtlKeysUnreadable  kittui.TextID = "control.keysunreadable"
	textCtlKeysFailed      kittui.TextID = "control.keysfailed"
)

var keptKeysTexts = map[kittui.TextID][2]string{
	textColBkKept:  {"Keys kept by", "Verwahrt von"},
	textBkKept:     {"kept by %s", "verwahrt von %s"},
	textBkKeptOpen: {"open for %s", "offen für %s"},
	textBkKeptSome: {"kept by %s, open for %s", "verwahrt von %s, offen für %s"},
	textBkKeptNone: {"no station keeps it", "keine Leitstelle verwahrt ihn"},
	textBkKeepKeysHint: {
		"A control station that keeps the backup keys of this host has no copy of some keys yet. Keep them now to make the copies: " +
			"each key is encrypted on this host so that only that station can read it.",
		"Eine Leitstelle, die die Backup-Schlüssel dieses Hosts verwahrt, hat von manchen Schlüsseln noch keine Kopie. " +
			"Verwahre sie jetzt, um die Kopien anzulegen: Jeder Schlüssel wird auf diesem Host so verschlüsselt, dass nur diese Leitstelle ihn lesen kann.",
	},
	textBkKeepKeysNothing: {"Every station that keeps the backup keys has a copy of each key.", "Jede Leitstelle, die die Backup-Schlüssel verwahrt, hat von jedem Schlüssel eine Kopie."},
	textKeyBkKeepKeys:     {"keep keys", "Schlüssel verwahren"},
	textAskBkKeepKeys: {
		"Encrypt the keys of all backup targets for the control stations that keep them?",
		"Die Schlüssel aller Backup-Ziele für die Leitstellen verschlüsseln, die sie verwahren?",
	},
	textWhatBkKeepKeys: {
		"Each key is decrypted here for a moment and encrypted again for every station that keeps the backup keys, so that only that station can read it. " +
			"The stations fetch their copies within a few minutes. Copies of stations that no longer exist are removed.",
		"Jeder Schlüssel wird hier kurz entschlüsselt und für jede Leitstelle, die die Backup-Schlüssel verwahrt, neu verschlüsselt, sodass nur diese Leitstelle ihn lesen kann. " +
			"Die Leitstellen holen ihre Kopien innerhalb weniger Minuten ab. Kopien von Leitstellen, die es nicht mehr gibt, werden entfernt.",
	},

	textCtlPanelBackupKeys: {"Backup keys", "Backup-Schlüssel"},
	textCtlKeysOff:         {"not kept", "nicht verwahrt"},
	textCtlKeysOffNote: {
		"This host was paired without keeping its backup keys. To keep them, an administrator of that host removes this station there and invites it again with the backup keys kept, which is the default.",
		"Dieser Host wurde gekoppelt, ohne dass seine Backup-Schlüssel verwahrt werden. Dafür entfernt ein Admin jenes Hosts diese Leitstelle dort und lädt sie neu ein, mit verwahrten Backup-Schlüsseln, wie es voreingestellt ist.",
	},
	textCtlKeysNoTargets: {"This host has no backup target.", "Dieser Host hat kein Backup-Ziel."},
	textCtlKeysKept:      {"kept since %s", "verwahrt seit %s"},
	textCtlKeysOpen:      {"open", "offen"},
	textCtlKeysOpenNote: {
		"The host has not encrypted the key of an open target for this station yet. On that host run sudo qhost backup target keep-keys, or open Backups, then targets, and choose keep keys.",
		"Der Host hat den Schlüssel eines offenen Ziels noch nicht für diese Leitstelle verschlüsselt. Führe auf jenem Host sudo qhost backup target keep-keys aus oder öffne Backups, dann Ziele, und wähle Schlüssel verwahren.",
	},
	textCtlKeysOld: {
		"This host is of an older version and does not offer to keep its backup keys. After its update, remove this station on that host and invite it again.",
		"Dieser Host hat eine ältere Version und bietet nicht an, seine Backup-Schlüssel zu verwahren. Entferne diese Leitstelle nach dem Update auf jenem Host und lade sie dort neu ein.",
	},
	textCtlKeysNoAnswer: {
		"The host has not answered, so its targets are not known here. What this station kept before stays: show keys lists it, also when the host is lost.",
		"Der Host hat nicht geantwortet, darum sind seine Ziele hier nicht bekannt. Was diese Leitstelle schon verwahrt, bleibt: Schlüssel zeigen listet es auf, auch wenn der Host verloren ist.",
	},
	textKeyCtlShowKeys:   {"show keys", "Schlüssel zeigen"},
	textTitleCtlShowKeys: {"Show the backup keys", "Backup-Schlüssel zeigen"},
	textAskCtlShowKeys: {
		"Show the backup keys kept of the host %s?",
		"Die verwahrten Backup-Schlüssel des Hosts %s zeigen?",
	},
	textWhatCtlShowKeys: {
		"The keys are decrypted with the own key of this station for the backup keys and shown here in plain text, also when the host cannot be reached. " +
			"They are written to no file or log. Only root can do this, and nothing is changed.",
		"Die Schlüssel werden mit dem eigenen Schlüssel dieser Leitstelle für die Backup-Schlüssel entschlüsselt und hier im Klartext gezeigt, auch wenn der Host nicht erreichbar ist. " +
			"Sie werden in keine Datei und kein Protokoll geschrieben. Nur root kann das, und nichts wird verändert.",
	},
	textTitleCtlKeysShown: {"Backup keys", "Backup-Schlüssel"},
	textCtlKeysShownFor:   {"Backup keys of the host %s", "Backup-Schlüssel des Hosts %s"},
	textCtlKeysShownNote: {
		"These are the keys of the repositories, in plain text. Copy what you need before closing: they are shown only now and are kept nowhere. " +
			"They open the repository of a target, but not its address or access: save those yourself.",
		"Das sind die Schlüssel der Repositorys im Klartext. Kopiere, was du brauchst, vor dem Schließen: Sie erscheinen nur jetzt und werden nirgends gespeichert. " +
			"Sie öffnen das Repository eines Ziels, nicht aber seine Adresse oder seinen Zugang: Die musst du selbst sichern.",
	},
	textCtlKeysShownNone: {"This station keeps no backup key of this host.", "Diese Leitstelle verwahrt keinen Backup-Schlüssel dieses Hosts."},
	textCtlKeysShownLine: {"kept %s, host key %s", "verwahrt %s, Host-Schlüssel %s"},
	textCtlKeysUnreadable: {
		"cannot be read: this station no longer has its own key for the backup keys. Pair with the host again to keep its keys anew.",
		"nicht lesbar: Diese Leitstelle hat ihren eigenen Schlüssel für die Backup-Schlüssel nicht mehr. Koppele erneut mit dem Host, um seine Schlüssel neu zu verwahren.",
	},
	textCtlKeysFailed: {"The backup keys cannot be shown", "Die Backup-Schlüssel lassen sich nicht zeigen"},
}

func keptKeysEnglish() map[kittui.TextID]string { return pickTexts(keptKeysTexts, 0) }

func keptKeysGerman() map[kittui.TextID]string { return pickTexts(keptKeysTexts, 1) }
