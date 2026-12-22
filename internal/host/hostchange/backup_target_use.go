package hostchange

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
)

// targetJobs are the jobs of the transient units qhost-backup-<target>-<job> that backuptarget runs.
var targetJobs = []string{"init", "adopt", "check", "space", "snapshots", jobBrowse, jobRead, "restore", "export"}

// requireTargetFree refuses to remove a target that the switched-on regular backup names, whether it runs or not, and
// a target with an active unit: the run, the weekly check or a transient unit of a job. Waiting would hold sudo and the
// lock of the journal for hours, and stopping a unit loses its state, so neither is done.
func (h BackupHost) requireTargetFree(ctx context.Context, name string) error {
	if err := requireListedTarget(name); err != nil {
		return err
	}
	s, _, err := backuprun.ReadSettings(h.path(backuprun.SettingsPath))
	if err != nil {
		return Refusef("%v; fix it or move it aside first", err)
	}
	units := make([]string, 0, len(targetJobs)+2)
	if s.Target == name {
		if h.TimerExists() {
			return Refusef("the regular backup uses the backup target %s; switch it off with %s or set it to another target first", name, ActionBackupDisable)
		}
		units = append(units, backuprun.ServiceUnit, backuprun.CheckServiceUnit)
	}
	for _, job := range targetJobs {
		units = append(units, "qhost-backup-"+name+"-"+job+".service")
	}
	for _, u := range units {
		sv, err := h.Services.Show(ctx, u)
		if errors.Is(err, hostservices.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		switch sv.Active {
		case "active", "activating", "reloading", "deactivating":
			return Refusef("%s is running on the backup target %s; remove the target after it has ended", u, name)
		}
	}
	return nil
}
