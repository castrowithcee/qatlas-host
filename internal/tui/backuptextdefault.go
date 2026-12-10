package tui

import (
	"maps"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of the backup switch, the default and the origin of a stack's backup.

// backupEnglish and backupGerman are all the texts of the backup forms.
func backupEnglish() map[kittui.TextID]string {
	return merged(merged(backupFormEnglish(), backupDefaultEnglish()), backupDatabaseEnglish())
}

func backupGerman() map[kittui.TextID]string {
	return merged(merged(backupFormGerman(), backupDefaultGerman()), backupDatabaseGerman())
}

func merged(a, b map[kittui.TextID]string) map[kittui.TextID]string {
	maps.Copy(a, b)
	return a
}

func backupDefaultEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldBackupEnabled:  "Backups for this stack",
		textHintBackupEnabled:   "off stops the automatic backups of this stack before a run; the lists below stay as they are",
		textBackupDefaultNote:   "Default backup: %s. Saving stores it as the stack's own setting.",
		textOriginConfigured:    "Set for this stack: %s",
		textOriginDefault:       "Default: %s",
		textOriginOffStack:      "Switched off for this stack.",
		textOriginOffHost:       "Switched off for the whole host.",
		textOriginNone:          "No backup: the stack has no data/ folder and no named volume.",
		textDetailBackupPaths:   "data directories: %s",
		textDetailBackupVolumes: "volumes: %s",
		textDetailKeep:          "keep the newest %d",
	}
}

func backupDefaultGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldBackupEnabled:  "Backups für diesen Stack",
		textHintBackupEnabled:   "aus stoppt die automatischen Backups dieses Stacks vor einem Lauf; die Listen unten bleiben erhalten",
		textBackupDefaultNote:   "Standard-Backup: %s. Beim Speichern wird es zur eigenen Einstellung des Stacks.",
		textOriginConfigured:    "Für diesen Stack eingestellt: %s",
		textOriginDefault:       "Standard: %s",
		textOriginOffStack:      "Für diesen Stack abgeschaltet.",
		textOriginOffHost:       "Für den ganzen Host abgeschaltet.",
		textOriginNone:          "Kein Backup: Der Stack hat weder einen Ordner data/ noch ein benanntes Volume.",
		textDetailBackupPaths:   "Datenordner: %s",
		textDetailBackupVolumes: "Volumes: %s",
		textDetailKeep:          "die neuesten %d behalten",
	}
}
