package hostchange

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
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

// RenewService writes the service of the regular backup anew from its settings and target. It runs as root, from
// the update that changes what the service does, and returns how to take that back.
func (h BackupHost) RenewService(ctx context.Context) (undo func(context.Context) error, err error) {
	s, err := h.settings()
	if err != nil {
		return nil, err
	}
	t, err := h.target(s)
	if err != nil {
		return nil, err
	}
	service, err := h.serviceFile(s, t)
	if err != nil {
		return nil, err
	}
	old, err := captureFile(service.path)
	if err != nil {
		return nil, err
	}
	put := func(ctx context.Context, content string) error {
		for _, c := range writeBackupFiles([]backupFile{{path: service.path, content: content}}) {
			if err := runFileStep(c, systemFileOps); err != nil {
				return err
			}
		}
		_, err := h.Env.Run(ctx, "systemctl", "daemon-reload")
		return err
	}
	undo = func(ctx context.Context) error { return put(ctx, string(old.Content)) }
	return undo, put(ctx, service.content)
}
