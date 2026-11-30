package service

import "github.com/castrowithcee/qatlas-host/internal/stackcheck"

// backupOff reads the host-wide backup switch afresh for a stack check.
func (r *repoService) backupOff() stackcheck.Option {
	return stackcheck.HostBackupOff(r.hostBackupOff != nil && r.hostBackupOff())
}
