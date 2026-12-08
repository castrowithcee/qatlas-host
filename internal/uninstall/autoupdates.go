package uninstall

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// systemdDir holds the drop-in folders qhost creates for the automatic updates; the folders of the apt and dnf settings
// belong to the system and are never removed.
const systemdDir = "/etc/systemd/system/"

// autoDirs are the drop-in folders of the automatic updates, which go while empty.
func autoDirs() []string {
	var dirs []string
	for _, p := range pkgmgr.AutoPaths() {
		if d := filepath.Dir(p); strings.HasPrefix(d, systemdDir) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// autoTargets is what the removal can delete for the automatic updates: the files of qhost and their folders.
// The package unattended-upgrades and the files of the system stay.
func autoTargets() []string { return append(pkgmgr.AutoPaths(), autoDirs()...) }

// planAutoUpdates adds the removal of the files the setup of the automatic updates wrote. A drop-in found
// sets reload, because systemd must read the units again, and a timer whose drop-in goes is restarted after
// that while it runs, so that it takes its own time again.
func (h Host) planAutoUpdates(plan *Plan, reload *bool, exists func(string) (bool, error), file func(string) error) error {
	for _, p := range pkgmgr.AutoPaths() {
		if err := file(p); err != nil {
			return err
		}
		ok, err := exists(p)
		if err != nil {
			return err
		}
		*reload = *reload || ok && strings.HasPrefix(p, systemdDir)
		if unit := strings.TrimSuffix(filepath.Base(filepath.Dir(p)), ".d"); ok && strings.HasSuffix(unit, ".timer") {
			plan.afterReload = append(plan.afterReload, h.restartTimer(unit))
		}
	}
	for _, dir := range autoDirs() {
		if ok, err := exists(dir); err != nil {
			return err
		} else if ok {
			plan.Steps = append(plan.Steps, Step{Command: "rmdir " + dir + " if it is empty", do: func(context.Context) error { return h.removeEmptyDir(dir) }})
		}
	}
	return nil
}

// restartTimer restarts the timer unit only while it runs (try-restart). Whether a running timer takes a changed
// OnCalendar from daemon-reload alone is not settled for every systemd version, so qhost does not rely on it.
func (h Host) restartTimer(unit string) Step {
	return Step{Command: "systemctl try-restart -- " + unit,
		do: func(ctx context.Context) error { return h.run(ctx, "systemctl", "try-restart", "--", unit) }}
}
