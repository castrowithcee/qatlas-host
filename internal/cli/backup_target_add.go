package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// maxSSHKeyFile bounds the private key file that add reads.
const maxSSHKeyFile = 64 << 10

// newBackupKey makes the key of the backups; tests replace it to know what to confirm.
var newBackupKey = backuptarget.NewKey

const backupAddLong = "add runs the action backup.add-target as root. The kinds and their settings, given as key=value:\n" +
	"  local  path=<absolute folder on the host or an extra disk>\n" +
	"  sftp   host=<name> user=<name> auth=key|password path=<folder on the server> [port=22]\n" +
	"  s3     endpoint=https://<host>[:port] bucket=<name> [path=<prefix in the bucket>]\n" +
	"  rest   url=https://<host>[:port][/path] [user=<name>]\n" +
	"--tool chooses the program that keeps the backups: restic (the default) for every kind, or borg for local and sftp.\n" +
	"borg reaches the server over SSH and needs borg on it as well (borg serve), so a server that offers only SFTP\n" +
	"needs restic. borg encrypts the repository with a key kept in the repository (repokey) that the key of the\n" +
	"backups opens; it reads that key from the credential through BORG_PASSCOMMAND, never from its environment.\n" +
	"The secrets are never arguments. For sftp with auth=key, --ssh-key-file names the private key without a passphrase,\n" +
	"which add reads; the password of sftp (which then needs the program sshpass) and of rest with a user and the access\n" +
	"key of s3 are asked for at the terminal without echo. add then makes a new key of the backups and shows it once.\n" +
	"Save it off the host, then type its last group to confirm: without that nothing is set up. The action encrypts the\n" +
	"key and the access with systemd-creds, creates the repository with restic init or borg init through the network of\n" +
	"this host, and adds the target to the list. If the init fails, the encrypted files are removed again. A first SSH\n" +
	"connection trusts the host key of the server and keeps it in the known hosts of root. 'sudo qhost host undo'\n" +
	"removes the target again; the repository at the target stays. It shows the sentence and the commands\n" +
	"with placeholders and asks before it asks for any secret; --confirm skips the question. For each control station that keeps the backup\n" +
	"keys of this host ('qhost control list') the key is encrypted as well, and the sentence names the stations. Only a\n" +
	"person at a terminal can set up a target.\n\n" +
	"--existing sets up a target at a repository that qhost made before, for example on a host that was lost, and runs the\n" +
	"action backup.attach-target: instead of making a key it asks for the key of the repository without echo, opens the\n" +
	"repository with it (restic cat config, borg list) and creates nothing. If the key is wrong or no repository is there,\n" +
	"the encrypted files are removed again and nothing else changes. Then it lists the snapshots, which 'sudo qhost backup\n" +
	"browse' and 'restore' take. The regular backup stays as it is. Several hosts may save to one repository: each removes\n" +
	"and checks only its own snapshots, and their backups need different times. Every such host needs a release of qhost\n" +
	"that has this option, since an earlier one also removes snapshots of the others."

func newBackupTargetAddCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var keyFile, tool string
	var existing bool
	cmd := &cobra.Command{
		Use:   "add <name> <kind> [key=value]... [--tool restic|borg] [--ssh-key-file <path>] [--existing]",
		Short: "Set up a target: create its repository and show its key once, or use one that exists (needs root)",
		Long:  backupAddLong,
		Args:  cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("backup target add"); err != nil {
				return err
			}
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "a backup target is set up by a person, who saves its key",
					NextStep: "Ask the person who runs the host to run 'sudo qhost backup target add'."}
			}
			if tool != string(backuptarget.ToolRestic) {
				args = append(args, "tool="+tool)
			}
			t, err := backupTargetArgs(args, keyFile)
			if err != nil {
				return err
			}
			id := hostchange.ActionBackupAddTarget
			if existing {
				id = hostchange.ActionBackupAttachTarget
			}
			action := append([]string{id}, args...)
			run := hostChange{args: action, question: "Set up the backup target " + args[0] + " and create its repository?",
				input: func() ([]byte, error) { return askBackupInput(c, args[0], t, keyFile, secrets) }}
			if existing {
				run.question = "Set up the backup target " + args[0] + " with the repository that exists there?"
				run.fields = func() []output.Field { return attachedFields(c, program, args[0]) }
				run.input = func() ([]byte, error) { return askExistingInput(c, t, keyFile, secrets) }
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), run)
		},
	}
	cmd.Flags().StringVar(&keyFile, "ssh-key-file", "", "private SSH key without passphrase of an sftp target with auth=key")
	cmd.Flags().StringVar(&tool, "tool", string(backuptarget.ToolRestic), "program that keeps the backups: restic, or borg for local and sftp")
	cmd.Flags().BoolVar(&existing, "existing", false, "use the repository that exists there and ask for its key, instead of creating one")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func backupTargetArgs(args []string, keyFile string) (backuptarget.Target, error) {
	if !backuptarget.ValidName(args[0]) {
		return backuptarget.Target{}, usageFailure("the name of a target has 1 to 32 lowercase letters, digits and dashes and starts with a letter",
			"Choose another name, such as offsite.")
	}
	t, err := backuptarget.ParseArgs(args[1], args[2:])
	if err != nil {
		return backuptarget.Target{}, usageFailure(err.Error(), "Correct the kind or the settings; see 'qhost backup target add --help'.")
	}
	if (keyFile != "") != (t.Kind == backuptarget.KindSFTP && t.Auth == backuptarget.AuthKey) {
		return backuptarget.Target{}, usageFailure("--ssh-key-file belongs to an sftp target with auth=key, which needs it",
			"Give --ssh-key-file with auth=key only.")
	}
	return t, nil
}

// askBackupInput asks a person at the terminal for the access, shows the new key and asks to type its last group.
// It returns the input of backup.add-target; a key that is not confirmed ends the command before anything runs.
func askBackupInput(c *cobra.Command, name string, t backuptarget.Target, keyFile string, secrets *redact.Redactor) ([]byte, error) {
	term, ok := stdinStream().(*os.File)
	if !ok || !isTerminal(term) {
		return nil, usageFailure("setting up a backup target asks a person at a terminal, and none is attached",
			"Run the command at a terminal, for example over SSH.")
	}
	access, err := askBackupAccess(c, term, t, keyFile)
	if err != nil {
		return nil, err
	}
	key, err := newBackupKey()
	if err != nil {
		return nil, changeFailed(err)
	}
	in := backuptarget.Input{Key: key, Access: access}
	for _, s := range in.Secrets() {
		secrets.Add(string(s))
	}
	w := c.ErrOrStderr()
	_, _ = fmt.Fprintf(w, "\nThe key of the backups of %s, shown only now:\n\n    %s\n\n", name, key)
	_, _ = fmt.Fprintf(w, "Save it off this host, for example in a password manager: without it the backups cannot be read once the host\n"+
		"is lost. While the host exists, 'sudo qhost backup target show-key %s' shows it again.\n", name)
	_, _ = fmt.Fprint(w, "Type the last group of the key (after the last dash) to confirm that you saved it: ")
	in.Confirm = strings.TrimSpace(readLine(term))
	if in.Confirm != backuptarget.ConfirmPart(key) {
		return nil, &cli.Failure{Code: output.CodeConfirmationDeclined, Message: "the key was not confirmed; nothing was set up",
			NextStep: "Run the command again; it makes a new key."}
	}
	return json.Marshal(in)
}

func askBackupAccess(c *cobra.Command, term *os.File, t backuptarget.Target, keyFile string) (backuptarget.Access, error) {
	var a backuptarget.Access
	var err error
	switch {
	case !t.NeedsAccess():
	case keyFile != "":
		a.PrivateKey, err = readSSHKeyFile(keyFile)
	case t.Kind == backuptarget.KindS3:
		if a.KeyID, err = askHidden(c, term, "Access key ID"); err == nil {
			a.SecretKey, err = askHidden(c, term, "Secret access key")
		}
	default:
		a.Password, err = askHidden(c, term, "Password of "+t.User)
	}
	return a, err
}

func askHidden(c *cobra.Command, term *os.File, what string) (string, error) {
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s (input is hidden): ", what)
	raw, err := readHidden(term)
	_, _ = fmt.Fprintln(c.ErrOrStderr())
	if err != nil {
		return "", &cli.Failure{Code: output.CodeRuntime, Message: "cannot read from the terminal", NextStep: "Run the command again.", Cause: err}
	}
	if len(raw) == 0 {
		return "", usageFailure("the entry is empty; nothing was set up", "Run the command again and enter a value.")
	}
	return string(raw), nil
}

// readSSHKeyFile reads a private key that ssh can use without a person: one without a passphrase.
func readSSHKeyFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", usageFailure("the SSH key file cannot be read: "+err.Error(), "Name a private key file that root can read.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSSHKeyFile+1))
	if err != nil || len(data) > maxSSHKeyFile {
		return "", usageFailure("the SSH key file cannot be read or is larger than 64 KiB", "Name a private key file.")
	}
	if _, err := ssh.ParseRawPrivateKey(data); err != nil {
		var missing *ssh.PassphraseMissingError
		if errors.As(err, &missing) {
			return "", usageFailure("the SSH key has a passphrase, which a backup cannot type", "Use a key without a passphrase that is made for the backups.")
		}
		return "", usageFailure("the file holds no private SSH key", "Name the private key, not the .pub file.")
	}
	return string(data), nil
}
