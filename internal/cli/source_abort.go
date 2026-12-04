package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// abortPreviewPaths bounds the paths the preview of an abort names.
const abortPreviewPaths = 20

// conflictOf reads the open operation and the unmerged paths from the list of changes.
func conflictOf(res control.SourceChangesResult) (operation string, files []string) {
	for _, c := range res.Changes {
		if c.Kind == control.ChangeConflict {
			files = append(files, c.Path)
		}
	}
	return res.Operation, files
}

// abortPreview says what the abort takes back and what it warns about.
func abortPreview(path, operation string, files []string) string {
	var b strings.Builder
	if operation == "" {
		fmt.Fprintf(&b, "%s has unmerged paths and no open operation, as a conflicting 'git stash pop' leaves.\n", path)
		b.WriteString("The abort restores the unmerged paths below from the last commit; other changes the stash brought stay in the folder, and the stash stays.\n")
	} else {
		fmt.Fprintf(&b, "%s has an open %s.\n", path, operation)
		fmt.Fprintf(&b, "The abort runs 'git %s --abort' and takes the folder back to its state before it.\n", operation)
	}
	if len(files) > 0 {
		b.WriteString("Unmerged paths:\n")
	}
	for i, f := range files {
		if i == abortPreviewPaths {
			fmt.Fprintf(&b, "  ... and %d more\n", len(files)-i)
			break
		}
		fmt.Fprintf(&b, "  %s\n", f)
	}
	b.WriteString("Any resolution you made by hand in these paths is lost. Files that are not versioned are not touched.\n")
	return b.String()
}

func newSourceAbortCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "abort <id|path> [--yes]",
		Short: "Abort a merge, rebase or other operation left open in a stack folder",
		Long: "abort takes a stack folder back to its state before the merge, rebase, cherry-pick, revert or mailbox apply\n" +
			"that was left open in it by hand, with the abort of that operation. When only unmerged paths are left and no\n" +
			"operation, as after a conflicting 'git stash pop', it restores those paths from the last commit; the stash\n" +
			"stays, and other changes the stash brought stay in the folder. It first shows the operation and the paths. A\n" +
			"resolution you made by hand in those paths is lost. Files that are not versioned or are ignored, such as\n" +
			"secrets.env and the data folders, are not touched. If the conflict changed after it was shown, nothing is\n" +
			"aborted. A stack the abort can touch with an active run refuses it. When nothing else holds a stack back, it is\n" +
			"rolled out again at the next poll, which starts at once. At a terminal it asks first (default no); without a\n" +
			"terminal it refuses unless --yes is given (with --agent, --yes is always needed). Run it with sudo.\n\n" +
			wrapHelp(changesNote),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("source abort takes exactly one argument, the id or path of the stack folder",
					"Run 'qhost source abort <id|path>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			path, err := routeSource(c, state, engine, args[0])
			if err != nil {
				return err
			}
			var read control.SourceChangesResult
			if err := credentialCall(c, state, control.SourceChangesCommand, control.SourceChangesArgs{Path: path}, &read); err != nil {
				return err
			}
			operation, files := conflictOf(read)
			if operation == "" && len(files) == 0 {
				return &cli.Failure{Code: output.Code(control.CodeNoConflict), Message: "the folder has no open merge, rebase or other operation to abort",
					NextStep: "Nothing needs to be aborted. 'qhost source changes <id|path>' lists the changes of the folder."}
			}
			// shown before the gate, so it is also there when the gate refuses for want of --yes
			fmt.Fprint(c.ErrOrStderr(), abortPreview(path, operation, files))
			return gate.Run(cobracli.Request{Question: "Abort it?"}, func() error {
				var res control.SourceAbortResult
				if err := credentialCall(c, state, control.SourceAbortCommand, control.SourceAbortArgs{Path: path, Operation: operation, Files: files}, &res); err != nil {
					return err
				}
				fields := []output.Field{{Name: "path", Value: res.Path}}
				if res.Operation != "" {
					fields = append(fields, output.Field{Name: "operation", Value: res.Operation})
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
			})
		},
	}
	addEngineFlag(cmd, &engine, folderEngineUsage, folderEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}
