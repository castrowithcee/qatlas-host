package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

const backupCredentialsName = "backup-kept-credentials"

// backupCredentialsTransition makes the backup and the weekly check of a host that switched the regular backup on with
// an earlier release keep the credentials of their target up to the last step, which they lost with systemd 252 of
// RHEL 9: the services are files that only a change of the backup writes.
var backupCredentialsTransition = transition{
	name: backupCredentialsName,
	done: func(_ context.Context, root string) (bool, error) {
		h := backupCheckHost()
		h.Root = root
		missing, err := h.KeptCredentialsMissing()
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
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: renewed %s and %s\n", backupCredentialsName, backuprun.ServicePath, backuprun.CheckServicePath)
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{backuprun.ServicePath, backuprun.CheckServicePath}, nil
	},
}
