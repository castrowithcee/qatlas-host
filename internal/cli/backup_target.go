package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// backupTargetsFile is the list of the backup targets; tests replace it.
var backupTargetsFile = func() string { return backuptarget.FilePath }

const backupLong = "The backups of the host go to targets off the host with restic or, for a folder or an SSH server, borg. A target\n" +
	"is a folder on the host or an extra disk, an SFTP server, an S3 bucket or a restic REST server. Its list holds no secret and is the file " + backuptarget.FilePath + "\n" +
	"(root:qhost, 0640). The key of the backups and the access to the target are encrypted with systemd-creds below\n" +
	backuptarget.CredentialDir + " and are never written in plain text; the tool runs in a transient systemd unit that\n" +
	"decrypts them into its private credential folder in memory. Setting up a target shows its key once and sets up\n" +
	"nothing until you confirm that you saved it: without the key the backups cannot be read once the host is lost.\n" +
	"enable switches the regular backup on to a target, at the backup place of the schedule: a timer and a service of\n" +
	"systemd run it, qhost does not; disable, run and settings switch it off, start it now and change its scope and\n" +
	"retention; status and snapshots show the last result and the snapshots of the last run; found lists backups with restic or borg that exist without qhost, and adopt takes one over\n" +
	"as the regular backup; browse lists the files of a snapshot and restore brings files and folders back as root. The machine key of the vault\n" +
	"is never in a backup. A restore of /etc or a folder above the drop-in " + hostvault.DropInPath + "\n" +
	"brings that drop-in back only while the key file " + hostvault.MachineKeyPath + " exists on the host, and the sentence says so;\n" +
	"without the file it is left out, so the host service still starts. Each restore is a journal entry with the target, the snapshot,\n" +
	"the paths or the stack and the result, shown by 'qhost host journal'.\n" +
	"Only root and the administrators of the group qhost may use these commands. Backups of a stack before an update are a different thing, see 'qhost stack backup'."

const backupTargetLong = "list reads the list of the targets and needs no sudo for an administrator in the group qhost. add, check,\n" +
	"snapshots, show-key, keep-keys and remove run the actions backup.add-target (backup.attach-target with --existing),\n" +
	"backup.check-target, backup.list-snapshots, backup.show-key, backup.keep-keys and backup.remove-target\n" +
	"of 'sudo qhost host apply' as root: each first shows the sentence and the exact commands on standard error and\n" +
	"without --confirm stops there with exit code 2. Each run is a journal entry and reaches the action log, never\n" +
	"with the key or the access. An agent cannot propose any of them. See 'qhost help host-admin'."

func init() {
	tools.Register("backup.target.list", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		r, err := backupTargetList()
		return encodeResult(r, err)
	})
}

func newHostBackupCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:               "backup",
		Short:             "Set up the regular backup of the host and its targets",
		Long:              backupLong,
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error { return hostEnv.requireAdmin() },
		RunE:              func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	target := &cobra.Command{
		Use:   "target",
		Short: "List, set up, check and remove the targets of the backups",
		Long:  backupTargetLong,
		RunE:  func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	target.AddCommand(newBackupTargetListCommand(program), newBackupTargetAddCommand(program, secrets),
		newBackupTargetCheckCommand(program, secrets), newBackupTargetSnapshotsCommand(program, secrets), newBackupTargetShowKeyCommand(program, secrets),
		newBackupTargetKeepKeysCommand(program, secrets), newBackupTargetRemoveCommand(program, secrets))
	group.AddCommand(target)
	group.AddCommand(newBackupRegularCommands(program, state, secrets)...)
	group.AddCommand(newBackupFoundCommand(program), newBackupAdoptCommand(program, secrets),
		newBackupBrowseCommand(program, secrets), newBackupCompareCommand(program), newBackupRestoreCommand(program, secrets), newBackupRestorePackagesCommand(program),
		newBackupRestoreRecipesCommand(program), newBackupRestoreAccountsCommand(program), newBackupRestoreDataCommand(program),
		newBackupRestoreServicesCommand(program), newBackupRestoreQhostCommand(program, secrets),
		newBackupRestoreDeployCommand(program), newBackupRestoreStacksCommand(program), newBackupRestoreFirewallCommand(program), newBackupRestoreSSHCommand(program),
		newBackupRestoreStationsCommand(program), newBackupGuidedCommand(program),
		newBackupRestoreStackCommand(program, secrets), newBackupExportCommand(program, secrets), newBackupArchiveCommand(program),
		newBackupImportCommand(program, secrets), newBackupImportStackCommand(program, secrets))
	return group
}

func newBackupTargetListCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the targets of the backups (reads only)",
		Long: "list prints each target with its kind, its tool (restic or borg), its repository without credentials, how it\n" +
			"logs in and the files of its encrypted key and access. It reads " + backuptarget.FilePath + "; a missing file means no target.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			result, err := backupTargetList()
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), result)
		},
	}
}

func backupTargetList() (output.Collection, error) {
	st, err := backuptarget.Read(backupTargetsFile())
	if err != nil {
		return output.Collection{}, &cli.Failure{Code: output.CodeRuntime, Message: "the backup targets cannot be read: " + err.Error(), Cause: err,
			NextStep: "Run the command as an administrator in the group qhost or with sudo; a damaged file is never changed, move it aside."}
	}
	result := output.Collection{Columns: []string{"name", "kind", "tool", "repository", "login", "key_file", "access_file"}}
	names := make([]string, 0, len(st.Targets))
	for name := range st.Targets {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		t := st.Targets[name]
		access := ""
		if t.NeedsAccess() {
			access = backuptarget.CredentialPath(backuptarget.AccessCredential(name))
		}
		result.Rows = append(result.Rows, output.Row{
			"name": name, "kind": string(t.Kind), "tool": string(t.Program()), "repository": t.Repository(), "login": backupLogin(t),
			"key_file": backuptarget.CredentialPath(backuptarget.KeyCredential(name)), "access_file": access,
		})
	}
	return result, nil
}

// backupLogin says in a word how the target is reached.
func backupLogin(t backuptarget.Target) string {
	switch {
	case t.Kind == backuptarget.KindSFTP:
		return "ssh-" + t.Auth
	case t.Kind == backuptarget.KindS3:
		return "access-key"
	case t.NeedsAccess():
		return "password"
	}
	return "none"
}

func newBackupTargetCheckCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "check <name>",
		Short: "Check that a target is reachable, its space and that its repository opens (needs root)",
		Long: "check runs the action backup.check-target as root. For a folder it shows the free space with df, for an SFTP\n" +
			"server with the df of sftp; S3 and a REST server report none. Then the tool opens the repository with the key\n" +
			"(restic cat config, borg list), which shows that the target is reachable and the key fits. The output of both appears on\n" +
			"standard error while they run. The check changes nothing.",
		Args: exactlyOne("target name"),
		RunE: func(c *cobra.Command, args []string) error {
			return runBackupAction(c, program, secrets, gate, hostChange{args: []string{hostchange.ActionBackupCheckTarget, args[0]},
				question: "Open the repository of the backup target " + args[0] + " with its key to check it?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newBackupTargetShowKeyCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "show-key <name>",
		Short: "Show the key of the backups of a target again (needs root)",
		Long: "show-key runs the action backup.show-key as root: systemd-creds decrypt reads the encrypted key and the report\n" +
			"shows it in the field key. The journal and the action log record that it was shown, never the key. An agent\n" +
			"cannot run it.",
		Args: exactlyOne("target name"),
		RunE: func(c *cobra.Command, args []string) error {
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "the key of the backups is shown to a person, not to an agent",
					NextStep: "Ask the person who runs the host to run 'sudo qhost backup target show-key " + args[0] + "'."}
			}
			var out bytes.Buffer
			fields := func() []output.Field {
				key := strings.TrimSpace(out.String())
				secrets.Add(key)
				return []output.Field{{Name: "key", Value: key}}
			}
			return runBackupAction(c, program, secrets, gate, hostChange{args: []string{hostchange.ActionBackupShowKey, args[0]},
				question: "Show the key of the backup target " + args[0] + " on this terminal?", live: &out, fields: fields})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newBackupTargetRemoveCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a target and its encrypted key from the host (needs root)",
		Long: "remove runs the action backup.remove-target as root: it deletes the encrypted key and access of the target and\n" +
			"takes it off the list, with the copies of the key for control stations; a station that fetched the key keeps it.\n" +
			"The repository at the target stays with its backups; from then on only the key you saved opens it. The change\n" +
			"cannot be undone.",
		Args: exactlyOne("target name"),
		RunE: func(c *cobra.Command, args []string) error {
			return runBackupAction(c, program, secrets, gate, hostChange{args: []string{hostchange.ActionBackupRemoveTarget, args[0]},
				question: "Remove the backup target " + args[0] + " with its key from this host?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// runBackupAction runs an action on a target as root, the way 'host apply' does.
func runBackupAction(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, gate *cobracli.Gate, run hostChange) error {
	if err := requireRoot(strings.TrimPrefix(c.CommandPath(), "qhost ")); err != nil {
		return err
	}
	return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), run)
}
