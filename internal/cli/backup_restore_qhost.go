package cli

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// restoreQhost lists what a snapshot holds of qhost; tests replace it.
var restoreQhost = hostchange.CheckRestoreQhost

const backupRestoreQhostLong = "restore-qhost brings qhost itself back from a snapshot of the old server: the state of the host service with its\n" +
	"message channels, credentials and pairings, its vault, and the configuration such as schedule, areas, port\n" +
	"reasons and profiles. Each is an entry; selected says whether the step takes it over and reason what to know\n" +
	"before, above all what this server has already and loses. The last rows name what stays out.\n\n" +
	"After your yes it runs the action backup.restore-qhost as root and reports each entry as applied, present or\n" +
	"skipped with the reason. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2). Everything is\n" +
	"extracted and checked before the host service stops. Then what this server has moves below\n" +
	"/var/lib/qhost-host/replaced, the old parts take its place and the service starts again. If anything fails on\n" +
	"the way, the previous state is put back and the service runs with it.\n\n" +
	"The vault opens with its passphrase, asked for without echo, or with --recovery-key with its recovery key. It\n" +
	"gets a new machine key when the old server opened it at its start; a strict vault stays strict. A wrong\n" +
	"passphrase changes nothing, so run the command again. With --stdin a program hands the secret over in one line.\n" +
	"--skip /var/lib/qhost/vault leaves the vault of this server as it is.\n\n" +
	"Not taken over are the security baseline, which is made anew from this server, the settings of recipes and VPN,\n" +
	"and the backup targets: those connected here stay, and the regular backup stays off until you switch it on. The\n" +
	"load history is taken over only with --add. The old change journal becomes an archive below\n" +
	"/var/lib/qhost-host/old-journal, which 'host journal' never shows.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input; an agent cannot run this command."

func newBackupRestoreQhostCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var recovery, stdin bool
	step := func(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
		found, err := restoreQhost(ctx, target, snapshot)
		return hostrestore.Checks(found), err
	}
	secret := func(c *cobra.Command, chosen []string) ([]byte, error) {
		if !slices.Contains(chosen, hostchange.RestoreQhostVault) {
			return nil, nil
		}
		prompt := secretPrompt{text: "Passphrase of the vault of the old server"}
		if recovery {
			prompt.text = "Recovery key of the vault of the old server"
		}
		values, err := readVaultSecrets(c, stdin, prompt)
		if err != nil {
			return nil, err
		}
		secrets.Add(values...)
		in := hostchange.RestoreVaultInput{Passphrase: values[0]}
		if recovery {
			in = hostchange.RestoreVaultInput{RecoveryKey: values[0]}
		}
		return json.Marshal(in)
	}
	cmd := newRestoreStepWith(program, "restore-qhost", "Bring the state, the vault and the configuration of qhost back from a snapshot (needs root)",
		backupRestoreQhostLong, hostchange.ActionBackupRestoreQhost, step, restoreOptions{secret: secret, scrub: secrets.Apply})
	cmd.Flags().BoolVar(&recovery, "recovery-key", false, "open the vault with its recovery key instead of the passphrase")
	cmd.Flags().BoolVar(&stdin, "stdin", false, "read the secret of the vault from standard input, for a program that hands it over")
	return cmd
}
