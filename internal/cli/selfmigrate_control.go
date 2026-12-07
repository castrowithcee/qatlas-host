package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlsetup"
)

const controlAccountName = "control-station-account"

// controlSetup is the account setup of the control stations; tests replace it. Root is set per run.
var controlSetup controlsetup.Host

// controlAccountTransition sets up the account of the control stations, its home with an empty key file, its login
// shell, and the rule and directory of the channel of the host service, where something of it is missing. Nothing
// else changes: no station is added, the file of keys keeps what it holds, and an account or group of that name
// that is not as the setup makes it stops the step with the reason, so the update is taken back. The host service
// opens the channel only if its directory exists at its start, which the restart after 'update migrate' gives it.
// The account, group and channel directory are taken back through the undo; the paths are backed up.
var controlAccountTransition = transition{
	name: controlAccountName,
	done: func(_ context.Context, root string) (bool, error) {
		missing, err := controlHost(root, nil).Missing()
		return len(missing) == 0, err
	},
	apply: func(ctx context.Context, root string) error {
		made, err := controlHost(root, func(fn func(context.Context) error) { onUndo(ctx, fn) }).Apply(ctx)
		if len(made) > 0 {
			_, _ = fmt.Fprintf(reportOf(ctx), "%s: made %s; the host service takes the channel at its next start\n", controlAccountName, strings.Join(made, ", "))
		}
		return err
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{control.StationHome, control.StationShell, control.StationTmpfilesConf}, nil
	},
}

func controlHost(root string, undo func(func(context.Context) error)) controlsetup.Host {
	h := controlSetup
	h.Root, h.OnUndo = root, undo
	return h
}
