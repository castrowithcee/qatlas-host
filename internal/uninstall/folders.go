package uninstall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/traefikfilter"
)

// planFolders adds the removal of what the webhook receiver, the drop folders for events and the channels for the
// control stations keep outside the state of the services: their tmpfiles rules and the folders of the receiver and of
// the instances. The rules go first,
// so a folder is not made again at boot. The root of the drop folders is the spool of the host service and goes
// with --purge only.
func (h Host) planFolders(plan *Plan, instances []deploysetup.Instance, exists func(string) (bool, error), file func(string) error) error {
	for _, p := range []string{deploysetup.HookTmpfilesConf, deploysetup.EventsTmpfilesConf, deploysetup.StationsTmpfilesConf, deploysetup.ProxySocketTmpfilesConf} {
		if err := file(p); err != nil {
			return err
		}
	}
	dirs := []string{traefikfilter.Dir, deploysetup.HookRunDir, deploysetup.SystemEventsDir(), deploysetup.StationsDir}
	for _, i := range instances {
		dirs = append(dirs, i.EventsDir())
	}
	for _, d := range dirs {
		if err := h.dir(plan, d, "rm -r "+d, exists); err != nil {
			return err
		}
	}
	h.planSELinux(plan)
	return nil
}

// planDropIns adds the removal of the drop-ins of the two units and of the folders they leave empty; a folder with
// another drop-in of the administrator stays. Then come the files of the automatic updates (planAutoUpdates) and the
// units of the regular backup (planBackups). A
// drop-in found sets reload, so systemd reloads.
func (h Host) planDropIns(plan *Plan, reload *bool, exists func(string) (bool, error), file func(string) error) error {
	for _, d := range [][2]string{{dropInFile, dropInDir}, {vaultDropIn, vaultDropInDir}} {
		if err := file(d[0]); err != nil {
			return err
		}
		ok, err := exists(d[0])
		if err != nil {
			return err
		}
		if ok {
			*reload = true
			dir := d[1]
			plan.Steps = append(plan.Steps, Step{Command: "rmdir " + dir + " if it is empty", do: func(context.Context) error { return h.removeEmptyDir(dir) }})
		}
	}
	if err := h.planAutoUpdates(plan, reload, exists, file); err != nil {
		return err
	}
	if err := h.planBackups(plan, reload, exists, file); err != nil {
		return err
	}
	return h.planProgramCheck(plan, reload, exists, file)
}

// planStations adds the removal of the files of the control stations: for each account the rule of its channel goes
// first, so the directory is not made again at boot, then the directory and the home with the keys of the stations,
// and last the link of the login shell. The accounts follow in planAccounts. The rootSettings go before them.
func (h Host) planStations(plan *Plan, exists func(string) (bool, error), file func(string) error) error {
	for _, p := range rootSettings {
		if err := file(p); err != nil {
			return err
		}
	}
	for _, a := range control.StationAccounts() {
		if err := file(a.TmpfilesConf()); err != nil {
			return err
		}
		for _, d := range stationDirs(a) {
			if err := h.dir(plan, d, "rm -r "+d, exists); err != nil {
				return err
			}
		}
	}
	switch info, err := os.Lstat(h.path(control.StationShell)); {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink == 0:
		return fmt.Errorf("%s is not a link; nothing was changed", control.StationShell)
	}
	plan.Steps = append(plan.Steps, Step{Command: "rm " + control.StationShell, do: func(context.Context) error { return h.removeLink(control.StationShell) }})
	return nil
}

// rootSettings name what may run as root without an approval: the orders of the control stations and the reaction to a
// suspicion of a break-in. They go also without --purge, so that a later installation starts without them.
var rootSettings = []string{stationperms.FilePath, breakin.SettingFile}

// stationDirs are the folders of an account of the control stations that go with everything in them.
func stationDirs(a control.StationAccount) []string { return []string{a.Endpoint().Dir, a.Home()} }

// removeLink deletes the symbolic link at the host path p; anything else stays.
func (h Host) removeLink(p string) error {
	info, err := os.Lstat(h.path(p))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink == 0:
		return fmt.Errorf("%s is not a link", p)
	}
	return os.Remove(h.path(p))
}

// overlaps reports whether a and b are the same path or one lies inside the other.
func overlaps(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// socketRunners are the station runners and the reaction to a suspicion of a break-in.
func socketRunners() []deploysetup.StationRunner {
	return append(deploysetup.StationRunners(), deploysetup.BreakInReaction())
}

// socketRunnerUnits are the unit files of the socketRunners.
func socketRunnerUnits() (out []string) {
	for _, r := range socketRunners() {
		out = append(out, r.SocketPath, r.TemplatePath)
	}
	return out
}

// runnerSockets adds the sockets of the socketRunners with their files to units and returns their names.
func runnerSockets(units map[string]string) (names []string) {
	for _, r := range socketRunners() {
		units[r.Socket] = r.SocketPath
		names = append(names, r.Socket)
	}
	return names
}
