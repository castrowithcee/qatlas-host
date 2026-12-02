package cli

import (
	"log/slog"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// newStackSizes builds the size measurement of one deploy service: its own engine, its own backup store and its
// own state file. A state file with an unknown format number stops the start, as every other store does.
func newStackSizes(target runTarget, backups *backup.Manager, hostOff func() bool, log *slog.Logger) (*stacksize.Service, error) {
	store, err := stacksize.OpenStore(target.stateDir)
	if err != nil {
		return nil, err
	}
	m := &stacksize.Measurer{
		Engine:    compose.SizeEngine{Exec: backups.Exec},
		BackupDir: filepath.Join(target.stateDir, "backups"),
		Backups:   backups.List,
		// The same switch the runs read, so the expected size follows the backup a run would make.
		HostBackupOff: hostOff,
	}
	return stacksize.New(m, store, log), nil
}
