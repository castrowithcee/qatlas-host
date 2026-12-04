package cli

import (
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newSourceMergeRemoteCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine, head, remote string
	cmd := &cobra.Command{
		Use:   "merge-remote <id|path> [--head <commit> --remote <commit>]",
		Short: "Merge the remote branch into the local commits of a stack folder and publish the merge",
		Long: "merge-remote is the second way out (next to follow-remote) when the working copy of a stack folder has commits\n" +
			"the remote branch lacks: it keeps them and publishes them. Without --head and --remote it shows what would\n" +
			"happen and changes nothing: the local commits the merge keeps, the stacks the next poll deploys again, and the\n" +
			"two commit ids to pass back. With both, it merges the remote commit into the branch without touching the\n" +
			"working copy (git merge-tree, needs git 2.38 or later; with an older git use follow-remote), makes a merge\n" +
			"commit, scans every commit that is not on the remote branch for secret-like files, pushes the merge as a plain\n" +
			"fast-forward and moves the branch to it. Changes that are not committed stay, and git refuses when one would be\n" +
			"overwritten. When the two sides change the same file differently, nothing is pushed or changed and the files are\n" +
			"named: resolve each by hand. When the branch or the remote moved since the preview, nothing is changed. It\n" +
			"refuses while a run is active, when a stack it touches or deploys again has local changes (see 'qhost source\n" +
			"changes') or does not load, and while a merge, rebase or cherry-pick is open: abort it first. There is no undo\n" +
			"once the merge is pushed. Run it with sudo; --output json gives the result as data.\n\n" +
			wrapHelp(changesNote),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("source merge-remote takes exactly one argument, the id or path of the stack folder",
					"Run 'qhost source merge-remote <id|path>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := checkFollowFlags(head, remote, ""); err != nil {
				return err
			}
			path, err := routeSource(c, state, engine, args[0])
			if err != nil {
				return err
			}
			var res control.SourceMergeRemoteResult
			a := control.SourceMergeRemoteArgs{Path: path, Head: head, Remote: remote}
			if err := credentialCall(c, state, control.SourceMergeRemoteCommand, a, &res); err != nil {
				return err
			}
			if !res.Merged && !structuredFormat(program.Format()) {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "Nothing was changed. To merge and publish, run: sudo qhost source merge-remote %s --head %s --remote %s\n",
					args[0], res.Head, res.Remote)
			}
			fields := followFields(program.Format(), control.SourceFollowRemoteResult{Path: res.Path, Head: res.Head, Remote: res.Remote,
				Commits: res.Commits, Truncated: res.Truncated, Redeploy: res.Redeploy, Followed: res.Merged})
			// followFields starts with path, head, remote and the followed flag, which is the merged flag here.
			fields.Fields[3].Name = "merged"
			if res.Commit != "" {
				fields.Fields = slices.Insert(fields.Fields, 4, output.Field{Name: "commit", Value: res.Commit})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), fields)
		},
	}
	cmd.Flags().StringVar(&head, "head", "", "the full commit id of the branch the preview showed")
	cmd.Flags().StringVar(&remote, "remote", "", "the full commit id of the remote branch the preview showed")
	addEngineFlag(cmd, &engine, folderEngineUsage, folderEngineNote)
	return cmd
}
