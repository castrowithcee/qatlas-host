package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreData lists the data of a snapshot; tests replace it.
var restoreData = hostchange.CheckRestoreData

const backupRestoreDataLong = "restore-data brings the files of the old server back from a snapshot: every folder and file right below /home,\n" +
	"/srv, /opt, /usr/local and /root, each an entry whose id is its path. state says whether it can come back;\n" +
	"selected says whether the step takes it over; detail says how much it holds; reason says what to know before.\n" +
	"The accounts of the same snapshot must be restored first with restore-accounts, so every file gets the owner\n" +
	"its account has here.\n\n" +
	"After your yes it runs the action backup.restore-data as root and reports each entry as applied, present or\n" +
	"skipped with the reason. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2). One entry that fails\n" +
	"does not hold back the others.\n\n" +
	"Only what is missing is added: a file with the same content counts as present, and one that differs stays and\n" +
	"is named. To see it, restore it into another folder with 'qhost backup restore --to'. Only a file in a home that\n" +
	"is still as /etc/skel of this server has it, never changed here, is replaced by the old one. A number that had no\n" +
	"account on the old server, such as that of a container, stays where nobody holds it here. A file whose old account\n" +
	"is not here, or whose number is taken here, goes to root and nobody else may use it.\n\n" +
	"The entries of /root are left out unless you name them with --add; they can change how this server is reached.\n" +
	"Never taken over are authorized_keys, the home of the administrator of the first setup, /opt/containerd, the\n" +
	"files of qhost and the data of rootless engines and their volumes.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input; an agent cannot run this command."

func newBackupRestoreDataCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-data", "Bring the files of /home, /srv, /opt, /usr/local and /root back from a snapshot (needs root)",
		backupRestoreDataLong, hostchange.ActionBackupRestoreData, func(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
			return hostrestore.Data(ctx, func(ctx context.Context) ([]hostchange.DataCheck, error) {
				return restoreData(ctx, target, snapshot)
			})
		})
}
