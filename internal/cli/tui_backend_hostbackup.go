package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// HostBackup reads the backup switch of the host from its file, as 'qhost stack backup host show' does. A file that
// cannot be used is the problem of the answer, not an error.
func (b *engineBackend) HostBackup(_ context.Context) (tui.HostBackupInfo, error) {
	off, _, err := backup.ReadHostSwitch(backupHostFile())
	if err != nil {
		return tui.HostBackupInfo{File: backupHostFile(), Problem: err.Error()}, nil
	}
	return tui.HostBackupInfo{Off: off, File: backupHostFile()}, nil
}

// HostBackupSet writes the switch file, as 'sudo qhost stack backup host on|off' does; no deploy service is involved.
func (b *engineBackend) HostBackupSet(ctx context.Context, on bool) (tui.HostBackupInfo, error) {
	err := backup.WriteHostSwitch(backupHostFile(), on)
	_ = recordLocalCtx(ctx, control.LocalBackupHost, err)
	if err != nil {
		return tui.HostBackupInfo{}, routeFailure(err)
	}
	return tui.HostBackupInfo{Off: !on, File: backupHostFile()}, nil
}
