package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreAccounts reads the accounts of a snapshot; tests replace it.
var restoreAccounts = hostchange.CheckRestoreAccounts

const backupRestoreAccountsLong = "restore-accounts brings the accounts and groups of the old server back from a snapshot, compared by name. It reads\n" +
	"passwd, group, shadow, gshadow, subuid and subgid in the snapshot and lists every entry. state says whether an\n" +
	"entry is new here, present or unusable; selected says whether the step takes it over; detail says what it gets,\n" +
	"with ADMINISTRATOR RIGHTS first where it could become root here; reason says what differs or why it is left out.\n\n" +
	"After your yes it runs the action backup.restore-accounts as root and reports each entry as applied, present or\n" +
	"skipped with the reason. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2). An account that fails is\n" +
	"removed again and does not hold back the others.\n\n" +
	"A missing account gets its old number, groups, shell, home and password; a locked one stays locked, and an empty\n" +
	"password is never taken over. A number that is taken here is replaced by a free one. qhost keeps the old and the\n" +
	"new number of every account and group for the restore of the files of the same snapshot (entry numbers:old-to-new,\n" +
	"stored with every run). Accounts and groups of the system are created by their packages, so restore those first.\n" +
	"The home is created empty but for the usual files; its content comes with the files.\n\n" +
	"What is here is never replaced: number, password, groups and keys of an account stay. root and the administrator\n" +
	"of the first setup are never changed. sudo and wheel are not taken for each other: an administrator of the other\n" +
	"family is named and stays without that right. Old SSH keys are entries of their own, left out unless you name them\n" +
	"with --add keys:<name>; they are added to those here. The ranges in /etc/subuid and /etc/subgid stay the same or\n" +
	"are left out with the reason.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input; an agent cannot run this command."

func newBackupRestoreAccountsCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-accounts", "Create the accounts and groups of the old server from a snapshot (needs root)",
		backupRestoreAccountsLong, hostchange.ActionBackupRestoreAccounts, func(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
			return hostrestore.Accounts(ctx, func(ctx context.Context) (hostchange.AccountChecks, error) {
				return restoreAccounts(ctx, target, snapshot)
			})
		})
}
