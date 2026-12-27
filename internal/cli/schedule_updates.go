package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
)

// updatesHost and backupHost are the hosts the timers of the automatic updates and of the regular backup are read
// and written on; tests point them at invented ones.
var (
	updatesHost = hostchange.DefaultAutoHost
	backupHost  = hostchange.DefaultBackupHost
)

// schedulePlaces lists the places of s with the backup and the updates of the host marked once qhost has set them up.
func schedulePlaces(s schedule.Schedule) []schedule.Place {
	return s.PlacesWith(backupHost().TimerExists(), updatesHost().TimerDropInExists())
}

// moveTimers moves the timers qhost set up, of the regular backup, of the automatic updates, of the comparison of the
// installed programs and of the look for changed system files, to their time in s. record is called for each timer that was touched, for the action log.
func moveTimers(ctx context.Context, s schedule.Schedule, record func(action string, err error)) error {
	var errs []error
	moved := func(attempted bool, err error, action, what string) {
		if attempted {
			record(action, err)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("the schedule was changed, but the time of %s was not moved: %w", what, err))
		}
	}
	for _, p := range s.Places() {
		var attempted bool
		var err error
		var action, what string
		switch p.Name {
		case schedule.PlaceBackup:
			action, what = control.LocalScheduleBackup, "the regular backup"
			attempted, err = backupHost().Reschedule(ctx, p.Days.Names(), p.Start, s.Zone)
		case schedule.PlaceHostUpdates:
			action, what = control.LocalScheduleUpdates, "the automatic updates"
			attempted, err = updatesHost().Reschedule(ctx, p.Days.Names(), p.Start, s.Zone)
		}
		moved(attempted, err, action, what)
	}
	attempted, err := rescheduleProgramCheck(ctx, s)
	moved(attempted, err, control.LocalScheduleProgramCheck, "the comparison of the installed programs")
	attempted, err = rescheduleFileCheck(ctx, s)
	moved(attempted, err, control.LocalScheduleFileCheck, "the look for changed system files")
	return errors.Join(errs...)
}
