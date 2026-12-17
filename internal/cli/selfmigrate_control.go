package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlsetup"
)

// controlSetup is the account setup of the control stations; tests replace it. Root and Account are set per run.
var controlSetup controlsetup.Host

// The accounts of the control stations, a step for each role: hosts that ran a release without the role propose have
// the first in their log already.
var (
	controlAccountTransition        = stationAccountTransition("control-station-account", control.StationRoleRead)
	controlProposeAccountTransition = stationAccountTransition("control-propose-account", control.StationRolePropose)
)

// stationAccountTransition sets up the account of the control stations of role, its home with an empty key file, its
// login shell, and the rule and directory of its channel of the host service, where something of it is missing. Nothing
// else changes: no station is added, the file of keys keeps what it holds, and an account or group of that name
// that is not as the setup makes it stops the step with the reason, so the update is taken back. The host service
// opens the channel only if its directory exists at its start, which the restart after 'update migrate' gives it.
// The account, group and channel directory are taken back through the undo; the paths are backed up.
func stationAccountTransition(name, role string) transition {
	account, _ := control.StationAccountOf(role)
	return transition{
		name: name,
		done: func(_ context.Context, root string) (bool, error) {
			missing, err := controlHost(root, account, nil).Missing()
			return len(missing) == 0, err
		},
		apply: func(ctx context.Context, root string) error {
			made, err := controlHost(root, account, func(fn func(context.Context) error) { onUndo(ctx, fn) }).Apply(ctx)
			if len(made) > 0 {
				_, _ = fmt.Fprintf(reportOf(ctx), "%s: made %s; the host service takes the channel at its next start\n", name, strings.Join(made, ", "))
			}
			return err
		},
		paths: func(context.Context, string) ([]string, []string) {
			return []string{account.Home(), control.StationShell, account.TmpfilesConf()}, nil
		},
	}
}

func controlHost(root string, account control.StationAccount, undo func(func(context.Context) error)) controlsetup.Host {
	h := controlSetup
	h.Root, h.Account, h.OnUndo = root, account, undo
	return h
}
