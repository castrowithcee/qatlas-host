package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The warnings during the observation after an update; each says when it ends and what the action does to it.
const (
	textObserveStop          kittui.TextID = "observe.stop"
	textObserveRestart       kittui.TextID = "observe.restart"
	textObserveDeploy        kittui.TextID = "observe.deploy"
	textObserveRollback      kittui.TextID = "observe.rollback"
	textObserveBackupRestore kittui.TextID = "observe.backuprestore"
	textObserveSettingsSet   kittui.TextID = "observe.settingsset"
)

func observeEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textObserveStop:          "%s is under observation after an update until %s. Stopping turns off the monitoring, so the automatic return to the old version no longer happens.",
		textObserveRestart:       "%s is under observation after an update until %s. Restarting interrupts a data migration that is still running.",
		textObserveDeploy:        "%s is under observation after an update until %s. A run ends the observation, and nothing returns the update automatically afterwards.",
		textObserveRollback:      "%s is under observation after an update until %s. The return is a run and ends the observation, and nothing returns the update automatically afterwards.",
		textObserveBackupRestore: "%s is under observation after an update until %s. Restoring replaces the current data, and a later automatic return restores the backup of the update over it again.",
		textObserveSettingsSet:   "%s is under observation after an update until %s. The settings are committed to the stack's repository, and the run that deploys them ends the observation, so nothing returns the update automatically afterwards.",
	}
}

func observeGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textObserveStop:          "%s steht nach einem Update unter Beobachtung bis %s. Stoppen schaltet die Überwachung ab, danach geht es nicht mehr automatisch auf die alte Version zurück.",
		textObserveRestart:       "%s steht nach einem Update unter Beobachtung bis %s. Ein Neustart unterbricht eine Datenmigration, die noch läuft.",
		textObserveDeploy:        "%s steht nach einem Update unter Beobachtung bis %s. Ein Lauf beendet die Beobachtung, danach setzt nichts das Update automatisch zurück.",
		textObserveRollback:      "%s steht nach einem Update unter Beobachtung bis %s. Der Rückweg ist ein Lauf und beendet die Beobachtung, danach setzt nichts das Update automatisch zurück.",
		textObserveBackupRestore: "%s steht nach einem Update unter Beobachtung bis %s. Wiederherstellen ersetzt die aktuellen Daten, und ein späterer automatischer Rückweg spielt das Backup des Updates wieder darüber ein.",
		textObserveSettingsSet:   "%s steht nach einem Update unter Beobachtung bis %s. Die Einstellungen werden in das Repository des Stacks committet, und der Lauf, der sie ausrollt, beendet die Beobachtung, danach setzt nichts das Update automatisch zurück.",
	}
}
