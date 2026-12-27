package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const backupBrowseLong = "browse runs the action backup.browse as root: restic or borg, the tool of the target, opens the repository with its key\n" +
	"and prints the files of the snapshot below the path (all of them by default), one per line, on standard error while\n" +
	"it runs. The snapshot is the ID that 'qhost backup snapshots' lists (for borg the name of the archive). restic from\n" +
	"version 0.17 lists one level of folders, borg everything below the path. It changes nothing. An agent cannot run it."

const backupRestoreLong = "restore runs the action backup.restore-files as root and brings files and folders of a snapshot of a target back.\n" +
	"Each path is absolute and clean, without a wildcard. Without --to they return to their old place, with --to <folder> below\n" +
	"that folder, each with its full path (/etc/hosts becomes <folder>/etc/hosts). Nothing is overwritten before the whole\n" +
	"selection is extracted into a private folder and read again against the repository; then each path is copied over the\n" +
	"old one with its owner and mode, file by file, and files that are not in the snapshot stay. Under SELinux they\n" +
	"get the labels of their place. The sentence lists every path, then the command asks; --confirm skips the question.\n" +
	"Where nobody can answer, it changes nothing (exit code 2). The overwritten files are not kept\n" +
	"and the change cannot be undone. A snapshot counts as from this server only when its /etc/machine-id is the one of this\n" +
	"host; a different or missing one counts as another server's, whatever the host name. Then a restore to the old place leaves\n" +
	"out the parts of /etc that belong to the old server (disks, network, machine-id, cloud, boot, accounts, credentials, packages,\n" +
	"SELinux), names each with its reason, and refuses one named by itself; into another folder with --to they always come back.\n" +
	"The run is a journal entry, never with the key. An agent cannot run it."

func newBackupBrowseCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "browse <target> <snapshot> [path]",
		Short: "List the files of a snapshot of a target (needs root)",
		Long:  backupBrowseLong,
		Args:  cobra.RangeArgs(2, 3),
		RunE: func(c *cobra.Command, args []string) error {
			return runBackupAction(c, program, secrets, gate, hostChange{args: append([]string{hostchange.ActionBackupBrowse}, args...),
				question: "Open the snapshot " + args[1] + " of the target " + args[0] + " with its key and list its files?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newBackupRestoreCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var to string
	cmd := &cobra.Command{
		Use:   "restore <target> <snapshot> <path>... [--to <folder>]",
		Short: "Restore files and folders of a snapshot, to their old place or into a folder (needs root)",
		Long:  backupRestoreLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 3 {
				return usageFailure("restore takes a target, a snapshot and at least one path",
					"Find the snapshot with 'qhost backup snapshots' and the paths with 'sudo qhost backup browse'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			return runBackupAction(c, program, secrets, gate, hostChange{args: append([]string{hostchange.ActionBackupRestoreFiles, args[0], args[1], to}, args[2:]...),
				question: "Restore " + shortText(strings.Join(args[2:], " ")) + " below " + to + " and overwrite what is there?"})
		},
	}
	cmd.Flags().StringVar(&to, "to", "/", "folder to restore into, below which each path keeps its full path; / is the old place")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
