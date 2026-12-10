package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const backupCheckName = "backup-check-units"

// backupCheckHost is the host this step changes; the step sets root, tests replace the rest.
var backupCheckHost = hostchange.DefaultBackupHost

// backupCheckTransition gives the weekly check of the backups to a host that switched on the regular backup with an
// earlier release: the program replaces on every update, but the units of the backup are files that only
// switching it on writes. Without the regular backup nothing changes.
var backupCheckTransition = transition{
	name: backupCheckName,
	done: func(_ context.Context, root string) (bool, error) {
		h := backupCheckHost()
		h.Root = root
		return !h.CheckUnitsMissing(), nil
	},
	apply: func(ctx context.Context, root string) error {
		h := backupCheckHost()
		h.Root = root
		onUndo(ctx, h.RemoveCheckUnits)
		if err := h.AddCheckUnits(ctx); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: installed %s and %s\n", backupCheckName, backuprun.CheckServicePath, backuprun.CheckTimerPath)
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{backuprun.CheckServicePath, backuprun.CheckTimerPath}, nil
	},
}
