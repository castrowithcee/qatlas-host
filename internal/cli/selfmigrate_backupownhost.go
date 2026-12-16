package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

const backupOwnHostName = "backup-own-host"

// backupOwnHostTransition makes the weekly check, and with borg the retention, of a host that switched the regular
// backup on with an earlier release look only at its own snapshots: other hosts may save to the same repository.
var backupOwnHostTransition = transition{
	name: backupOwnHostName,
	done: func(_ context.Context, root string) (bool, error) {
		h := backupCheckHost()
		h.Root = root
		missing, err := h.OwnHostMissing()
		return !missing, err
	},
	apply: func(ctx context.Context, root string) error {
		h := backupCheckHost()
		h.Root = root
		undo, err := h.RenewServices(ctx)
		if undo != nil {
			onUndo(ctx, undo)
		}
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: renewed %s and %s\n", backupOwnHostName, backuprun.ServicePath, backuprun.CheckServicePath)
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{backuprun.ServicePath, backuprun.CheckServicePath}, nil
	},
}
