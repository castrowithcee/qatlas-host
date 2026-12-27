package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const backupExportLong = "export runs the action backup.export as root and writes a snapshot of a target, or one folder of it, as an archive file\n" +
	"on this host. The suffix of the file chooses the format: .tar or .zip. restic writes both itself; borg writes tar and\n" +
	"qhost turns its stream into zip (a hard link becomes a symbolic link, and zip keeps no owners).\n" +
	"Devices and pipes are left out. The file is new:\n" +
	"it is created with the mode 0600 and the user that ran sudo as its owner, written under a hidden temporary name in the\n" +
	"same folder and only when complete put under its name, so an interrupted run leaves no half file. An existing file is\n" +
	"never overwritten and no link is followed. The folder must exist. --path names a folder: the tool writes a single file as it is, not as an archive, and the export is refused. The archive holds the files of the snapshot in plain, with the\n" +
	"secrets of the host in them (keys, passwords, tokens): keep it private, move it with scp, delete it when it is no longer\n" +
	"needed. It asks after the sentence; --confirm skips the question, for scripts. An agent cannot run it."

const backupArchiveLong = "archive checks an archive file (tar or zip) the way an import does and lists what it holds: path, kind, size, mode and\n" +
	"owner (a zip archive has none), without unpacking anything. Names are shown as they are read below the folder the archive\n" +
	"is unpacked into: a leading slash is dropped, and a name with .. , a link in the path of another entry, a device, a pipe,\n" +
	"a compressed archive, too many entries or more data than half the free space on the disk fail the check and name the\n" +
	"cause. With paths, it also says which of them the archive does not hold. It needs no root, only the right to read the file."

const backupImportLong = "import runs the action backup.import-files as root and brings files and folders of an archive file (tar or zip) back,\n" +
	"to their old place or, with --to <folder>, below that folder, each with its full path as 'qhost backup archive' lists it.\n" +
	"The path / with --to takes the whole archive into the folder. The archive is not trusted: qhost first checks all of it, then\n" +
	"unpacks the selection into a private folder (0700, root) and refuses an entry outside it, a device, a pipe and more data than\n" +
	"half the free space; setuid and setgid bits are dropped. Only when everything is there is each path copied over the old\n" +
	"one, file by file with the owner and mode of a tar archive (a zip archive has no owners, so its files belong to root);\n" +
	"files that are not in the archive stay. Under SELinux they get the labels of their place.\n" +
	"The sentence lists every path, then the command asks; --confirm skips the question. Where nobody can answer, it changes nothing (exit code 2). The overwritten files are not kept and the change cannot be undone. An archive counts as from this server only when its /etc/machine-id is the one of this\n" +
	"host; a different or missing one counts as another server's. Then an import to the old place leaves out the parts of /etc that\n" +
	"belong to the old server, names each with its reason and refuses one named by itself; with --to <folder> they always come\n" +
	"back. An agent cannot run it."

const backupImportStackLong = "import-stack runs the action backup.import-stack as root and brings a stack back from an archive\n" +
	"file (tar or zip) that holds its data folders, volumes and dumps with their full paths, as an export of a snapshot does. It\n" +
	"works like 'qhost backup restore-stack': the deploy service names the parts, the archive is checked and unpacked into a\n" +
	"private folder first, only then the stack stops, its folders and volumes are replaced, the dumps are loaded and the stack\n" +
	"starts. If a step after the stop fails, the stack stays stopped. The command asks after the sentence; --confirm skips the question.\n" +
	"Where nobody can answer, it changes nothing (exit code 2). The replaced data is not kept. For a stack of a rootless engine the archive must be a tar of a whole snapshot,\n" +
	"which holds the record of the engines; a zip archive has no owners, and a tar that borg exports has no ACLs. An agent\n" +
	"cannot run it."

func newBackupExportCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var where string
	cmd := &cobra.Command{
		Use:   "export <target> <snapshot> <file.tar|file.zip> [--path <folder>]",
		Short: "Write a snapshot, or a folder of it, as a tar or zip archive file on this host (needs root)",
		Long:  backupExportLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 3 {
				return usageFailure("export takes a target, a snapshot and the file to write",
					"Find the snapshot with 'qhost backup snapshots'; name the file with the suffix .tar or .zip.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if where != "" {
				args = append(args, where)
			}
			return runBackupAction(c, program, secrets, gate, hostChange{args: append([]string{hostchange.ActionBackupExport}, args...),
				question: "Write the snapshot " + args[1] + " in plain, with the secrets in it, to " + args[2] + "?"})
		},
	}
	cmd.Flags().StringVar(&where, "path", "", "absolute folder of the snapshot to export, not a single file; the whole snapshot by default")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newBackupArchiveCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "archive <file> [path]...",
		Short: "Check an archive file (tar or zip) and list what it holds (reads only)",
		Long:  backupArchiveLong,
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			l, err := hostchange.InspectArchive(args[0], args[1:]...)
			if err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err,
					NextStep: "Nothing was changed. Export the archive again, or restore from the target with 'qhost backup restore'."}
			}
			if len(l.Unmatched) > 0 {
				return &cli.Failure{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("the archive holds nothing at %v", l.Unmatched),
					NextStep: "Run 'qhost backup archive " + args[0] + "' without a path to see its names."}
			}
			if l.More > 0 {
				fmt.Fprintf(c.ErrOrStderr(), "%d more entries are not listed: %d files, %d folders, %d links, %d bytes in all.\n", l.More, l.Files, l.Dirs, l.Links, l.Bytes)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), archiveRows(l))
		},
	}
}

func archiveRows(l backuptarget.Listing) output.Collection {
	res := output.Collection{Columns: []string{"path", "kind", "size", "mode", "owner", "target"}}
	for _, e := range l.Entries {
		owner := ""
		if e.UID >= 0 {
			owner = strconv.Itoa(e.UID) + ":" + strconv.Itoa(e.GID)
		}
		res.Rows = append(res.Rows, output.Row{"path": "/" + e.Path, "kind": string(e.Kind), "size": e.Size, "mode": fmt.Sprintf("%04o", uint32(e.Mode.Perm())), "owner": owner, "target": e.Target})
	}
	return res
}

func newBackupImportCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var to string
	cmd := &cobra.Command{
		Use:   "import <file> <path>... [--to <folder>]",
		Short: "Restore files and folders of an archive file (tar or zip), to their old place or into a folder (needs root)",
		Long:  backupImportLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 2 {
				return usageFailure("import takes an archive file and at least one path",
					"Look at the archive with 'qhost backup archive <file>' and name the paths as it lists them.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			return runBackupAction(c, program, secrets, gate, hostChange{args: append([]string{hostchange.ActionBackupImportFiles, args[0], to}, args[1:]...),
				question: "Restore " + shortText(strings.Join(args[1:], " ")) + " from the archive below " + to + " and overwrite what is there?"})
		},
	}
	cmd.Flags().StringVar(&to, "to", "/", "folder to restore into, below which each path keeps its full path; / is the old place")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newBackupImportStackCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var engine string
	cmd := &cobra.Command{
		Use:   "import-stack <file> <stack>",
		Short: "Restore the data folders, volumes and database dumps of a stack from an archive file, with a stop and start of the stack (needs root)",
		Long:  backupImportStackLong,
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("backup import-stack"); err != nil {
				return err
			}
			parts, err := partsOfRestore(c, engine, args[1])
			if err != nil {
				return err
			}
			return runBackupAction(c, program, secrets, gate, hostChange{args: append([]string{hostchange.ActionBackupImportStack, args[0], args[1]}, parts...),
				question: "Stop the stack " + args[1] + " and replace its data with the archive?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	addEngineFlag(cmd, &engine, stackEngineUsage, restoreEngineNote)
	return cmd
}
