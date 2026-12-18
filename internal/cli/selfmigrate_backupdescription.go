package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

const backupDescriptionName = "backup-description"

// backupDescriptionTransition makes the regular backup of a host that switched it on with an earlier release describe
// the host and save the paths that came with it: the service is a file that only a change of the backup writes.
var backupDescriptionTransition = transition{
	name: backupDescriptionName,
	done: func(_ context.Context, root string) (bool, error) {
		h := backupCheckHost()
		h.Root = root
		missing, err := h.DescriptionMissing()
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
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: renewed %s\n", backupDescriptionName, backuprun.ServicePath)
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{backuprun.ServicePath}, nil
	},
}
