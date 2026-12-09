package uninstall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// planFolders adds the removal of what the webhook receiver and the drop folders for events keep outside the state
// of the services: their tmpfiles rules and the folders of the receiver and of the instances. The rules go first,
// so a folder is not made again at boot. The root of the drop folders is the spool of the host service and goes
// with --purge only.
func (h Host) planFolders(plan *Plan, instances []deploysetup.Instance, exists func(string) (bool, error), file func(string) error) error {
	for _, p := range []string{deploysetup.HookTmpfilesConf, deploysetup.EventsTmpfilesConf} {
		if err := file(p); err != nil {
			return err
		}
	}
	dirs := []string{deploysetup.HookRunDir, deploysetup.SystemEventsDir()}
	for _, i := range instances {
		dirs = append(dirs, i.EventsDir())
	}
	for _, d := range dirs {
		if err := h.dir(plan, d, "rm -r "+d, exists); err != nil {
			return err
		}
	}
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
	return h.planBackups(plan, reload, exists, file)
}

// planStations adds the removal of the files of the control stations: the rule of their channel goes first, so the
// directory is not made again at boot, then the directory, the home with the keys of the stations and the link of
// the login shell. The accounts follow in planAccounts.
func (h Host) planStations(plan *Plan, exists func(string) (bool, error), file func(string) error) error {
	if err := file(control.StationTmpfilesConf); err != nil {
		return err
	}
	for _, d := range []string{control.StationEndpoint().Dir, control.StationHome} {
		if err := h.dir(plan, d, "rm -r "+d, exists); err != nil {
			return err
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
