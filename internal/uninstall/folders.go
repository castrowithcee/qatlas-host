package uninstall

import "github.com/castrowithcee/qatlas-host/internal/deploysetup"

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
