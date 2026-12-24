package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of a running observation after an update, in the Stacks table and the stack detail.
const (
	textStateObserving   kittui.TextID = "state.observing"
	textObserveUntil     kittui.TextID = "observe.until"
	textObserveStepLabel kittui.TextID = "observe.steplabel"
	textObserveStep      kittui.TextID = "observe.step"
	textObserveTo        kittui.TextID = "observe.to"
	textObserveExplain   kittui.TextID = "observe.explain"
	textLeftMinutes      kittui.TextID = "observe.leftmin"
	textLeftHours        kittui.TextID = "observe.lefthours"
	textLeftHoursMin     kittui.TextID = "observe.lefthoursmin"
)

func observeViewEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textStateObserving:   "observed until %s",
		textObserveUntil:     "update %s until %s, %s left",
		textObserveStepLabel: "Update",
		textObserveStep:      "from %s to %s",
		textObserveTo:        "to %s",
		textObserveExplain:   "A failure until the end gets a restart. If it persists, Qatlas Host rolls the update back with the backup, and data written since the update is lost. After the end the normal repair applies, with restarts only.",
		textLeftMinutes:      "%d min",
		textLeftHours:        "%d h",
		textLeftHoursMin:     "%d h %d min",
	}
}

func observeViewGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textStateObserving:   "beobachtet bis %s",
		textObserveUntil:     "Update %s bis %s, noch %s",
		textObserveStepLabel: "Update",
		textObserveStep:      "von %s auf %s",
		textObserveTo:        "auf %s",
		textObserveExplain:   "Ein Ausfall bis zum Ende bekommt einen Neustart. Hält er an, rollt Qatlas Host das Update mit dem Backup zurück, und Daten seit dem Update gehen dabei verloren. Nach dem Ende gilt die normale Reparatur, nur mit Neustarts.",
		textLeftMinutes:      "%d Min.",
		textLeftHours:        "%d Std.",
		textLeftHoursMin:     "%d Std. %d Min.",
	}
}
