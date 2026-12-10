package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const backupAdoptLong = "adopt takes over a backup with restic that 'sudo qhost backup found' lists, by its id, and runs the action\n" +
	"backup.adopt as root. <name> is the name of the backup target it becomes; <kind> and the settings name the repository\n" +
	"the backup uses, as for 'qhost backup target add': local path=, sftp host= user= auth=key|password path= [port=],\n" +
	"s3 endpoint= bucket= [path=], rest url= [user=]. The secrets are never arguments: --ssh-key-file names the private\n" +
	"key of sftp with auth=key, any other access is asked for at the terminal without echo, and so is the key (password)\n" +
	"the repository has used so far. The action encrypts the key and the access with systemd-creds and opens the\n" +
	"repository with restic cat config to check the key; if that fails, it removes the encrypted files again and changes\n" +
	"nothing else. Then it adds the target, switches the regular backup on to it at the backup place of the schedule like\n" +
	"'qhost backup enable' and switches off what started the old backup: a timer with systemctl disable --now, a line of\n" +
	"cron by commenting out that one line behind a mark of qhost that names the id. The files of borgmatic and\n" +
	"resticprofile stay as they are. From then on the repository receives the scope of the regular backup of qhost; the\n" +
	"snapshots in it stay. A backup with borg or borgmatic is refused, since the targets of qhost run restic only, and so\n" +
	"is any while the regular backup of qhost is switched on. 'sudo qhost host undo' starts the old timer or cron line\n" +
	"again, switches the regular backup off and removes the target with its encrypted key; the repository stays. Without\n" +
	"--confirm it shows the sentence and the commands, asks for nothing and exits with code 2. Only a person at a terminal\n" +
	"can take over a backup."

func newBackupAdoptCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var keyFile string
	cmd := &cobra.Command{
		Use:   "adopt <id> <name> <kind> [key=value]... [--ssh-key-file <path>]",
		Short: "Take over a backup with restic that exists without qhost as the regular backup (needs root)",
		Long:  backupAdoptLong,
		Args:  cobra.MinimumNArgs(3),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("backup adopt"); err != nil {
				return err
			}
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "a backup is taken over by a person, who types the key of its repository",
					NextStep: "Ask the person who runs the host to run 'sudo qhost backup adopt'."}
			}
			action, f, t, err := backupAdoptAction(args, keyFile)
			if err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			if unconfirmed != nil {
				return applyChange(c, program, secrets, action, 0, unconfirmed)
			}
			input, err := askAdoptInput(c, f, args[1], t, keyFile, secrets)
			if err != nil {
				return err
			}
			return applyChangeTo(c, program, secrets, action, 0, nil,
				changeRun{live: c.ErrOrStderr(), secret: input, fields: func() []output.Field { return nil }})
		},
	}
	cmd.Flags().StringVar(&keyFile, "ssh-key-file", "", "private SSH key without passphrase of an sftp target with auth=key")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// backupAdoptAction finds the backup and builds the action; the plan refuses what cannot be taken over, such as a
// backup with borg, before anything is asked.
func backupAdoptAction(args []string, keyFile string) ([]string, backupforeign.Finding, backuptarget.Target, error) {
	t, err := backupTargetArgs(args[1:], keyFile)
	if err != nil {
		return nil, backupforeign.Finding{}, t, err
	}
	var f backupforeign.Finding
	for _, found := range backupforeign.Detect(backupFoundRoot).Findings {
		if found.ID == args[0] {
			f = found
		}
	}
	if f.ID == "" {
		return nil, f, t, usageFailure("no backup with the id "+args[0]+" is found", "Run 'sudo qhost backup found' and use an id it lists.")
	}
	days, start, zone, err := backupPlace()
	if err != nil {
		return nil, f, t, err
	}
	action := append([]string{hostchange.ActionBackupAdopt}, hostchange.BackupAdoptArgs(f, args[1], days, start, zone, t)...)
	if _, err := changeEnv.registry().Preview(action[0], action[1:]); err != nil {
		return nil, f, t, usageFailure(err.Error(), "Nothing was changed; see 'qhost backup adopt --help'.")
	}
	return action, f, t, nil
}

// askAdoptInput names the backup and its new target, then asks a person at the terminal for the access and the key.
func askAdoptInput(c *cobra.Command, f backupforeign.Finding, name string, t backuptarget.Target, keyFile string,
	secrets *redact.Redactor) ([]byte, error) {
	term, ok := stdinStream().(*os.File)
	if !ok || !isTerminal(term) {
		return nil, usageFailure("taking over a backup asks a person at a terminal for the key of its repository, and none is attached",
			"Run the command at a terminal, for example over SSH.")
	}
	repo := f.Repository
	if repo == "" {
		repo = "a repository that qhost could not read"
	}
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "The backup %s with %s, started by %s %s, uses %s.\nqhost takes it over as the backup target %s at %s.\n",
		f.ID, f.Tool, f.Trigger, f.Source, repo, name, t.Repository())
	access, err := askBackupAccess(c, term, t, keyFile)
	if err != nil {
		return nil, err
	}
	key, err := askHidden(c, term, "Key (password) of the repository")
	if err != nil {
		return nil, err
	}
	in := backuptarget.Input{Key: key, Access: access}
	for _, s := range in.Secrets() {
		secrets.Add(string(s))
	}
	return json.Marshal(in)
}
