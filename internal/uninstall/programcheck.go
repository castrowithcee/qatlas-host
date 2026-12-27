package uninstall

import (
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
)

// programCheckUnits are the timers and the services of the daily comparison of the installed programs (package programcheck)
// and of the daily look for changed system files (package filecheck). Their state folders go with --purge.
func programCheckUnits() []unitStop {
	return []unitStop{
		{programcheck.TimerPath, []string{"disable", "--now", "--", programcheck.TimerUnit}},
		{programcheck.ServicePath, []string{"stop", "--", programcheck.ServiceUnit}},
		{filecheck.TimerPath, []string{"disable", "--now", "--", filecheck.TimerUnit}},
		{filecheck.ServicePath, []string{"stop", "--", filecheck.ServiceUnit}},
	}
}

// stateDirs are the folders of units of the system that --purge deletes.
func stateDirs() []string { return append(backupDirs(), programcheck.StateDir, filecheck.StateDir) }

// planProgramCheck stops the timers and what they started before the files go.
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

func programCheckPaths() []string {
	return []string{programcheck.TimerPath, programcheck.ServicePath, filecheck.TimerPath, filecheck.ServicePath}
}
