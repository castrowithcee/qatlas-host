package uninstall

import "github.com/castrowithcee/qatlas-host/internal/host/programcheck"

// programCheckUnits are the timer and the service of the daily comparison of the installed programs (package programcheck).
// Its state folder, which holds the last result only, goes with --purge.
func programCheckUnits() []unitStop {
	return []unitStop{
		{programcheck.TimerPath, []string{"disable", "--now", "--", programcheck.TimerUnit}},
		{programcheck.ServicePath, []string{"stop", "--", programcheck.ServiceUnit}},
	}
}

// stateDirs are the folders of units of the system that --purge deletes.
func stateDirs() []string { return append(backupDirs(), programcheck.StateDir) }

// planProgramCheck stops the timer and a running comparison before both files go.
func (h Host) planProgramCheck(plan *Plan, reload *bool, exists func(string) (bool, error), file func(string) error) error {
	units := programCheckUnits()
	if err := h.planUnitStops(plan, reload, exists, units); err != nil {
		return err
	}
	for _, u := range units {
		if err := file(u.path); err != nil {
			return err
		}
	}
	return nil
}
