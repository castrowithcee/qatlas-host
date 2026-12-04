package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// takeNote says what each --take does to the file.
var takeNote = map[string]string{
	"mine":    "takes the file of the branch that is checked out; the file as it stands in the folder is replaced",
	"theirs":  "takes the file of the branch that was merged in; the file as it stands in the folder is replaced",
	"working": "takes the file as it stands in the folder, which must have no conflict markers left",
}

// openMergeOf reads the open merge from the list of changes: its head and merge head, or a refusal when the
// folder has no open merge, or an operation that can only be aborted.
func openMergeOf(res control.SourceChangesResult) (head, mergeHead string, err error) {
	switch {
	case res.Operation == "" && res.MergeHead == "":
		return "", "", &cli.Failure{Code: output.Code(control.CodeNoConflict), Message: "the folder has no open merge",
			NextStep: "'qhost source changes <id|path>' lists the changes of the folder."}
	case res.Operation != "merge" || res.Head == "" || res.MergeHead == "":
		return "", "", &cli.Failure{Code: output.Code(control.CodeInvalid), Message: "the open " + res.Operation + " can only be aborted, not continued here",
			NextStep: "Run 'sudo qhost source abort <id|path>' to take the folder back to before it."}
	}
	return res.Head, res.MergeHead, nil
}

func newSourceResolveCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine, take string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "resolve <id|path> <file> --take mine|theirs|working [--yes]",
		Short: "Resolve one unmerged file of a merge left open in a stack folder",
		Long: "resolve settles one file of a merge that was left open in the stack folder by hand ('qhost source changes' lists\n" +
			"it with the kind conflict and the operation merge). --take mine takes the file of the branch that is checked\n" +
			"out, --take theirs the file of the branch that was merged in, and a side that has no such file deletes it.\n" +
			"--take working takes the file as it stands in the folder, for a file you edited by hand, and is refused while\n" +
			"conflict markers are left in it. The file as it stands in the folder is replaced by mine and theirs. When every\n" +
			"file is resolved, 'qhost source commit-merge' commits the merge. It reads the head and the merge head from\n" +
			"'qhost source changes' and binds to them: when the merge changed after that, nothing is resolved. A rebase or\n" +
			"cherry-pick cannot be continued here, only aborted with 'qhost source abort'. A stack of the file with an\n" +
			"active run refuses it. At a terminal it asks first (default no); without a terminal it refuses unless --yes is\n" +
			"given (with --agent, --yes is always needed). Run it with sudo.\n\n" + wrapHelp(changesNote),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return usageFailure("source resolve takes the stack folder and one file",
					"Run 'qhost source resolve <id|path> <file> --take mine|theirs|working'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if _, ok := takeNote[take]; !ok {
				return usageFailure("--take must be mine, theirs or working", "Pass --take mine, --take theirs or --take working.")
			}
			path, err := routeSource(c, state, engine, args[0])
			if err != nil {
				return err
			}
			var read control.SourceChangesResult
			if err := credentialCall(c, state, control.SourceChangesCommand, control.SourceChangesArgs{Path: path}, &read); err != nil {
				return err
			}
			head, mergeHead, err := openMergeOf(read)
			if err != nil {
				return err
			}
			// shown before the gate, so it is also there when the gate refuses for want of --yes
			fmt.Fprintf(c.ErrOrStderr(), "%s has an open merge. Resolving %s with --take %s %s.\n", path, args[1], take, takeNote[take])
			return gate.Run(cobracli.Request{Question: "Resolve it?"}, func() error {
				a := control.SourceResolveArgs{Path: path, File: args[1], Take: take, Head: head, MergeHead: mergeHead}
				var res control.SourceResolveResult
				if err := credentialCall(c, state, control.SourceResolveCommand, a, &res); err != nil {
					return err
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "path", Value: res.Path}, {Name: "file", Value: res.File}, {Name: "take", Value: res.Take}}})
			})
		},
	}
	cmd.Flags().StringVar(&take, "take", "", "which file settles the conflict: mine, theirs or working (required)")
	addEngineFlag(cmd, &engine, folderEngineUsage, folderEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func newSourceCommitMergeCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine, head, mergeHead string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "commit-merge <id|path> --head <commit> --merge-head <commit> [--yes]",
		Short: "Commit a merge whose files are all resolved",
		Long: "commit-merge ends a merge that was left open in the stack folder once 'qhost source resolve' settled every file:\n" +
			"it makes the merge commit with the two parents and pushes it as a plain fast-forward when the source has a\n" +
			"remote, and only then moves the branch. --head and --merge-head are the full commit ids that 'qhost source\n" +
			"changes' shows for the open merge; when either changed since, nothing is committed. Secret-like files in the\n" +
			"commits to publish stop it, and a remote that refuses the push, such as a protected branch, is reported with\n" +
			"its reason. Every stack of the folder must load and have no active run, and nothing overrides that. The\n" +
			"commit names the person behind sudo. After the push there is no undo; before it, 'qhost source abort' takes\n" +
			"the folder back. Afterwards the normal run starts at once. At a terminal it asks first (default no); without a\n" +
			"terminal it refuses unless --yes is given (with --agent, --yes is always needed). Run it with sudo.\n\n" + wrapHelp(changesNote),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("source commit-merge takes exactly one argument, the id or path of the stack folder",
					"Run 'qhost source commit-merge <id|path> --head <commit> --merge-head <commit>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if head == "" || mergeHead == "" {
				return usageFailure("--head and --merge-head are required", "Pass the commit ids that 'qhost source changes' shows for the open merge.")
			}
			path, err := routeSource(c, state, engine, args[0])
			if err != nil {
				return err
			}
			question := fmt.Sprintf("Commit the merge of %s into %s and publish it? There is no undo after the push.", shortCommit(mergeHead), path)
			return gate.Run(cobracli.Request{Question: question}, func() error {
				a := control.SourceCommitMergeArgs{Path: path, Head: head, MergeHead: mergeHead, SudoUID: uint32(changeEnv.sudoUID())}
				var res control.SourceCommitMergeResult
				if err := credentialCall(c, state, control.SourceCommitMergeCommand, a, &res); err != nil {
					return err
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "path", Value: res.Path}, {Name: "commit", Value: res.Commit}}})
			})
		},
	}
	cmd.Flags().StringVar(&head, "head", "", "the full commit id of the checked-out branch, as 'source changes' shows it (required)")
	cmd.Flags().StringVar(&mergeHead, "merge-head", "", "the full commit id of the merged branch, as 'source changes' shows it (required)")
	addEngineFlag(cmd, &engine, folderEngineUsage, folderEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

// mergeFields names the commits of an open merge in the list of changes.
func mergeFields(res control.SourceChangesResult) []output.Field {
	var fields []output.Field
	if res.Head != "" {
		fields = append(fields, output.Field{Name: "head", Value: res.Head})
	}
	if res.MergeHead != "" {
		fields = append(fields, output.Field{Name: "merge_head", Value: res.MergeHead})
	}
	return fields
}
