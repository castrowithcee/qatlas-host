package uninstall

import (
	"context"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// backupUnits are the timers and the services of the regular backup and of its weekly check (package backuprun), which the removal deletes. Its
// settings and the list of the targets in /etc/qhost, the encrypted keys and the repositories at the targets stay.
func backupUnits() []string {
	return []string{backuprun.TimerPath, backuprun.ServicePath, backuprun.CheckTimerPath, backuprun.CheckServicePath}
}

// backupDirs are the cache and state folders of the regular backup and of its weekly check, which only --purge deletes.
// They hold derived data that the next run writes again, the repositories and keys lie elsewhere.
func backupDirs() []string {
	return []string{backuprun.CacheDir, backuprun.StateDir, backuprun.CheckCacheDir, backuprun.CheckStateDir}
}

// planBackups adds the removal of the regular backup where it is set up: the timer is stopped and disabled and a
// running backup stopped before both files go. A unit found sets reload, because systemd must read the units again.
func (h Host) planBackups(plan *Plan, reload *bool, exists func(string) (bool, error), file func(string) error) error {
	if err := h.planUnitStops(plan, reload, exists, []unitStop{
		{backuprun.TimerPath, []string{"disable", "--now", "--", backuprun.TimerUnit}},
		{backuprun.ServicePath, []string{"stop", "--", backuprun.ServiceUnit}},
		{backuprun.CheckTimerPath, []string{"disable", "--now", "--", backuprun.CheckTimerUnit}},
		{backuprun.CheckServicePath, []string{"stop", "--", backuprun.CheckServiceUnit}},
	}); err != nil {
		return err
	}
	for _, p := range backupUnits() {
		if err := file(p); err != nil {
			return err
		}
	}
	return nil
}

// unitStop is a unit file and the arguments of systemctl that stop its unit.
type unitStop struct {
	path string
	args []string
}

// planUnitStops stops each unit whose file is there.
func (h Host) planUnitStops(plan *Plan, reload *bool, exists func(string) (bool, error), units []unitStop) error {
	for _, u := range units {
		ok, err := exists(u.path)
		if err != nil {
			return err
		}
		if ok {
			args := u.args
			plan.Steps = append(plan.Steps, Step{Command: "systemctl " + strings.Join(args, " "),
				do: func(ctx context.Context) error { return h.run(ctx, "systemctl", args...) }})
			*reload = true
		}
	}
	return nil
}
