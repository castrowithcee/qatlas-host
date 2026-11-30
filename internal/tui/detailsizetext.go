package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Size section of the stack detail.
const (
	textDetailSize   kittui.TextID = "detail.size"
	textSizeData     kittui.TextID = "size.data"
	textSizeVolume   kittui.TextID = "size.volume"
	textSizeImages   kittui.TextID = "size.images"
	textSizeBackup   kittui.TextID = "size.backup"
	textSizeExpected kittui.TextID = "size.expected"
	textSizeFree     kittui.TextID = "size.free"
	textSizeMeasured kittui.TextID = "size.measured"
	textSizeAtLeast  kittui.TextID = "size.atleast"
	textSizeFromBkp  kittui.TextID = "size.from.backup"
	textSizeFromSet  kittui.TextID = "size.from.settings"
	textSizeFromDef  kittui.TextID = "size.from.default"
	textSizeFromNone kittui.TextID = "size.from.none"
	textSizeLow      kittui.TextID = "size.low"
	textSizeMissing  kittui.TextID = "size.missing"
)

func detailSizeEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailSize:   "Size",
		textSizeData:     "Data (data/): %s",
		textSizeVolume:   "Volume %s: %s",
		textSizeImages:   "Images (%d): %s, layers that images share count once per image",
		textSizeBackup:   "Last backup: %s",
		textSizeExpected: "Next backup expected: %s (%s)",
		textSizeFree:     "Free where backups are kept: %s",
		textSizeMeasured: "Measured %s",
		textSizeAtLeast:  "at least %s",
		textSizeFromBkp:  "last backup",
		textSizeFromSet:  "backup settings",
		textSizeFromDef:  "default backup",
		textSizeFromNone: "no backup",
		textSizeLow:      "Little space for the backup: less is free than the next backup is expected to need. The backup is not blocked.",
		textSizeMissing:  "Not determined: %s",
	}
}

func detailSizeGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailSize:   "Größe",
		textSizeData:     "Daten (data/): %s",
		textSizeVolume:   "Volume %s: %s",
		textSizeImages:   "Images (%d): %s, Layer, die Images teilen, zählen je Image",
		textSizeBackup:   "Letztes Backup: %s",
		textSizeExpected: "Nächstes Backup erwartet: %s (%s)",
		textSizeFree:     "Frei am Ablageort der Backups: %s",
		textSizeMeasured: "Gemessen %s",
		textSizeAtLeast:  "mindestens %s",
		textSizeFromBkp:  "letztes Backup",
		textSizeFromSet:  "Backup-Einstellungen",
		textSizeFromDef:  "Standard-Backup",
		textSizeFromNone: "kein Backup",
		textSizeLow:      "Wenig Platz für das Backup: Es ist weniger frei, als das nächste Backup voraussichtlich braucht. Das Backup wird nicht blockiert.",
		textSizeMissing:  "Nicht ermittelt: %s",
	}
}
