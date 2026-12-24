package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the kept backup keys: the column and the hint on the Backups targets page.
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
)

var keptKeysTexts = map[kittui.TextID][2]string{
	textColBkKept:  {"Keys kept by", "Verwahrt von"},
	textBkKept:     {"kept by %s", "verwahrt von %s"},
	textBkKeptOpen: {"open for %s", "offen für %s"},
	textBkKeptSome: {"kept by %s, open for %s", "verwahrt von %s, offen für %s"},
	textBkKeptNone: {"no station keeps it", "keine Leitstelle verwahrt ihn"},
	textBkKeepKeysHint: {
		"Some control stations have no copy of a backup key yet.",
		"Manche Leitstellen haben noch keine Kopie eines Backup-Schlüssels.",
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
}

func keptKeysEnglish() map[kittui.TextID]string { return pickTexts(keptKeysTexts, 0) }

func keptKeysGerman() map[kittui.TextID]string { return pickTexts(keptKeysTexts, 1) }
