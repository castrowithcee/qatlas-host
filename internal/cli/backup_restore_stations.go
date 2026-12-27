package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreStations reads the control stations of a snapshot; tests replace it.
var restoreStations = hostchange.CheckRestoreStations

const backupRestoreStationsLong = "restore-stations couples the control stations of the old server to this one, from the key files of the accounts\n" +
	"qhost-control and qhost-control-propose of a snapshot. It lists each station with its name, whether it may only\n" +
	"read or also propose, and the fingerprint of its key. The last rows name what is left out.\n\n" +
	"After your yes it runs the action backup.restore-stations as root. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2).\n\n" +
	"The snapshot counts as foreign input: a line is taken only when it is exactly what qhost writes, and is written\n" +
	"anew. Open invitations are left out, invite those stations again. A station that is here stays, and a name that\n" +
	"is here with another key is not replaced. The accounts must be set up, which 'sudo qhost update migrate' does.\n" +
	"Permissions to run actions without an approval do not come along: give them anew with\n" +
	"'sudo qhost control permission add'.\n\n" +
	"A station reads this host without a warning only when this host also has the SSH keys of the old server. Take\n" +
	"them over with 'sudo qhost backup restore-ssh'.\n\n" +
	"Nobody is locked out, so there is no deadline. 'sudo qhost host undo <id>', with the id from 'qhost host journal',\n" +
	"removes exactly the added lines.\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing. An agent cannot run\n" +
	"this command."

func newBackupRestoreStationsCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-stations", "Couple the control stations of the old server from a snapshot (needs root)",
		backupRestoreStationsLong, hostchange.ActionBackupRestoreStations, stationStep)
}

func stationStep(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
	found, err := restoreStations(ctx, target, snapshot)
	return hostrestore.Checks(found), err
}
