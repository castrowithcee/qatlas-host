package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// RuntimeCopyMissing reports whether the regular backup is switched on with a service an earlier release wrote, which
// saves the live runtime databases of the deploy instances instead of a copy.
func (h BackupHost) RuntimeCopyMissing() (bool, error) {
	if _, err := os.Lstat(h.path(backuprun.ServicePath)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	cur, err := captureFile(h.path(backuprun.ServicePath))
	return err == nil && cur.Existed && !backuprun.SavesRuntimeData(string(cur.Content)), err
}

// DescriptionMissing reports whether the regular backup is switched on with a service an earlier release wrote, which
// neither describes the host nor saves the paths that came with the description.
func (h BackupHost) DescriptionMissing() (bool, error) {
	if _, err := os.Lstat(h.path(backuprun.ServicePath)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	cur, err := captureFile(h.path(backuprun.ServicePath))
	return err == nil && cur.Existed && !backuprun.Describes(string(cur.Content)), err
}

// PackageDomainMissing reports whether the regular backup is switched on with a service an earlier release wrote,
// whose package list SELinux answers with a denial in the audit log.
func (h BackupHost) PackageDomainMissing() (bool, error) {
	if _, err := os.Lstat(h.path(backuprun.ServicePath)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	cur, err := captureFile(h.path(backuprun.ServicePath))
	return err == nil && cur.Existed && !backuprun.KeepsPackageDomain(string(cur.Content)), err
}

// RenewService writes the service of the regular backup anew from its settings and target. It runs as root, from
// the update that changes what the service does, and returns how to take that back.
func (h BackupHost) RenewService(ctx context.Context) (undo func(context.Context) error, err error) {
	return h.renew(ctx, h.serviceFile)
}

// OwnHostMissing reports whether the regular backup is switched on with a weekly check an earlier release wrote, which
// takes the last snapshot of the repository, whichever host made it. With borg that release also names and prunes the
// archives without regard to the host.
func (h BackupHost) OwnHostMissing() (bool, error) {
	if _, err := os.Lstat(h.path(backuprun.CheckServicePath)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	cur, err := captureFile(h.path(backuprun.CheckServicePath))
	return err == nil && cur.Existed && !backuprun.ChecksOwnHost(string(cur.Content)), err
}

// KeptCredentialsMissing reports whether the regular backup is switched on with a service or a weekly check an earlier
// release wrote, whose later steps find no credentials of the target with systemd 252 of RHEL 9.
func (h BackupHost) KeptCredentialsMissing() (bool, error) {
	for _, p := range []string{backuprun.ServicePath, backuprun.CheckServicePath} {
		if _, err := os.Lstat(h.path(p)); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		cur, err := captureFile(h.path(p))
		if err != nil {
			return false, err
		}
		if cur.Existed && !backuprun.KeepsCredentials(string(cur.Content)) {
			return true, nil
		}
	}
	return false, nil
}

// RenewServices is RenewService for the service of the backup and the service of its weekly check.
func (h BackupHost) RenewServices(ctx context.Context) (undo func(context.Context) error, err error) {
	return h.renew(ctx, h.serviceFile, h.checkServiceFile)
}

// renew writes the unit files that make builds from the settings and the target, and returns how to take that back.
func (h BackupHost) renew(ctx context.Context, makes ...func(backuprun.Settings, backuptarget.Target) (backupFile, error)) (func(context.Context) error, error) {
	s, err := h.settings()
	if err != nil {
		return nil, err
	}
	t, err := h.target(s)
	if err != nil {
		return nil, err
	}
	var files, old []backupFile
	for _, build := range makes {
		f, err := build(s, t)
		if err != nil {
			return nil, err
		}
		cur, err := captureFile(f.path)
		if err != nil {
			return nil, err
		}
		files, old = append(files, f), append(old, backupFile{path: f.path, content: string(cur.Content)})
	}
	put := func(ctx context.Context, files []backupFile) error {
		for _, c := range writeBackupFiles(files) {
			if err := runFileStep(c, systemFileOps); err != nil {
				return err
			}
		}
		_, err := h.Env.Run(ctx, "systemctl", "daemon-reload")
		return err
	}
	return func(ctx context.Context) error { return put(ctx, old) }, put(ctx, files)
}
