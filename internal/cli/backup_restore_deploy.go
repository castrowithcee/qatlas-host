package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreDeploy lists the deploy services of a snapshot; tests replace it.
var restoreDeploy = hostchange.CheckRestoreDeploy

const backupRestoreDeployLong = "restore-deploy sets up the deploy services of the old server from a snapshot, the one of the system engine and the\n" +
	"one of each rootless engine it had, and binds their sources again. Each engine and each source is an entry.\n" +
	"Restore the accounts with restore-accounts and the folders of the stacks with restore-data first, and install\n" +
	"Docker with restore-recipes; a rootless engine must be set up for its user here.\n\n" +
	"After your yes it runs the action backup.restore-deploy as root and reports each entry as applied, present or\n" +
	"skipped with the reason. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2). One entry that fails\n" +
	"does not hold back the others.\n\n" +
	"An engine gets what is missing of its message channels, credentials, deploy keys and settings; what is here and\n" +
	"differs stays and is named. The history of its runs, its dumps and the rights given to agents and control\n" +
	"stations are not taken over. Every source is bound with all of its stacks stopped, so nothing is rolled out\n" +
	"before restore-stacks brought the data back. A remote source needs its deploy key and the host key of its git\n" +
	"server, which come with the engine.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input; an agent cannot run this command."

func newBackupRestoreDeployCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-deploy", "Set up the deploy services of the old server and bind their sources with stopped stacks (needs root)",
		backupRestoreDeployLong, hostchange.ActionBackupRestoreDeploy, func(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
			found, err := restoreDeploy(ctx, target, snapshot)
			return hostrestore.Checks(found), err
		})
}
