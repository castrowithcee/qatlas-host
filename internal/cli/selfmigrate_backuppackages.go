package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

const backupPackageListName = "backup-package-list"

// backupPackageListTransition renews the service of the regular backup of a host with rpm that switched it on with an
// earlier release, so that its package list no longer leaves a denial of SELinux in the audit log.
var backupPackageListTransition = transition{
	name: backupPackageListName,
	done: func(_ context.Context, root string) (bool, error) {
		h := backupCheckHost()
		h.Root = root
		missing, err := h.PackageDomainMissing()
		return !missing, err
	},
	apply: func(ctx context.Context, root string) error {
		h := backupCheckHost()
		h.Root = root
		undo, err := h.RenewService(ctx)
		if undo != nil {
			onUndo(ctx, undo)
		}
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: renewed %s\n", backupPackageListName, backuprun.ServicePath)
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{backuprun.ServicePath}, nil
	},
}
