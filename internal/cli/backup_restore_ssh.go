package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreSSH reads SSH of a snapshot and of this server; tests replace it.
var restoreSSH = hostchange.CheckRestoreSSH

const backupRestoreSSHLong = "restore-ssh takes the SSH keys and the SSH settings of the old server over from a snapshot. It lists the keys of\n" +
	"the server as one entry with their fingerprints and each setting of sshd_config and sshd_config.d with what\n" +
	"becomes of it. Run it after the other steps.\n\n" +
	"After your yes it runs the action backup.restore-ssh as root. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2).\n\n" +
	"SSH keys of the server: the entry host-keys is chosen by default, so that clients that know the old server do not\n" +
	"warn. That is safe only when both hold: the old server is off for good, and no attacker ever had access to it.\n" +
	"Otherwise leave it out with --skip host-keys. Clients that already know the present key of this server warn once\n" +
	"and forget it with 'ssh-keygen -R <address>'. A type of key the old server did not have keeps the key of this\n" +
	"server. Each key is taken only when its private and its public part belong together and sshd accepts it.\n\n" +
	"Settings: what this server sets itself stays, above all its hardening and its port. Only settings come that\n" +
	"cannot lock anybody out and name no program and no file. One that opens more, such as X11 forwarding, comes only\n" +
	"when you name it with --add. Everything else, such as AllowUsers, Match blocks and lists of ciphers, is listed\n" +
	"with the reason, so that you can set it by hand.\n\n" +
	"All of it is one change with a deadline, checked with sshd before SSH reloads. Sessions that are open stay open.\n" +
	"Log in anew and confirm it with 'sudo qhost host confirm <id>', or the previous keys and settings are back after\n" +
	"10 minutes, also when your session ends or the server restarts. --revert-after sets another time from 1m to 24h.\n" +
	"The previous keys are kept for root only until then and deleted afterwards.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The snapshot\n" +
	"counts as foreign input. An agent cannot run this command."

func newBackupRestoreSSHCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepWith(program, "restore-ssh", "Take the SSH keys and settings of the old server over from a snapshot (needs root)",
		backupRestoreSSHLong, hostchange.ActionBackupRestoreSSH, sshStep, restoreOptions{deadline: true})
}

func sshStep(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
	found, err := restoreSSH(ctx, target, snapshot)
	return hostrestore.Checks(found), err
}
