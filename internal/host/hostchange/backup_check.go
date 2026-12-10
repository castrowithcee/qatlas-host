package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// CheckUnitsMissing reports whether the regular backup is switched on without the units of its weekly check, which is
// how a host that switched the backup on with an earlier release has it.
func (h BackupHost) CheckUnitsMissing() bool {
	_, err := os.Lstat(h.path(backuprun.CheckTimerPath))
	return h.TimerExists() && errors.Is(err, fs.ErrNotExist)
}

// AddCheckUnits writes the service and the timer of the weekly check from the settings and the target of the regular
// backup and starts the timer. It runs as root, from the update that brings the check to a host that has the backup.
func (h BackupHost) AddCheckUnits(ctx context.Context) error {
	s, err := h.settings()
	if err != nil {
		return err
	}
	t, err := h.target(s)
	if err != nil {
		return err
	}
	service, err := h.checkServiceFile(s, t)
	if err != nil {
		return err
	}
	files := []backupFile{service, {path: h.path(backuprun.CheckTimerPath), content: backuprun.CheckTimer()}}
	for _, c := range writeBackupFiles(files) {
		if err := runFileStep(c, systemFileOps); err != nil {
			return err
		}
	}
	for _, argv := range [][]string{{"daemon-reload"}, {"enable", "--now", "--", backuprun.CheckTimerUnit}} {
		if _, err := h.Env.Run(ctx, "systemctl", argv...); err != nil {
			return err
		}
	}
	return nil
}

// RemoveCheckUnits stops the timer of the weekly check and deletes its units again; it takes back AddCheckUnits.
func (h BackupHost) RemoveCheckUnits(ctx context.Context) error {
	_, _ = h.Env.Run(ctx, "systemctl", "disable", "--now", "--", backuprun.CheckTimerUnit)
	for _, p := range []string{backuprun.CheckTimerPath, backuprun.CheckServicePath} {
		if err := os.Remove(h.path(p)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	_, err := h.Env.Run(ctx, "systemctl", "daemon-reload")
	return err
}
