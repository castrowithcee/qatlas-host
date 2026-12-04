package cli

import (
	"fmt"
	"regexp"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

var followCommitRe = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

func newSourceFollowRemoteCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine, head, remote, undo string
	cmd := &cobra.Command{
		Use:   "follow-remote <id|path> [--head <commit> --remote <commit> | --undo <ref> --head <commit>]",
		Short: "Let a stack folder follow its remote branch again, keeping its local commits under a ref",
		Long: "follow-remote is the way out when the working copy of a stack folder has commits the remote branch lacks (for\n" +
			"example after an aborted git pull with a local commit) and settings and updates refuse with 'the working copy has\n" +
			"commits the branch lacks'. Without --head and --remote it shows what would happen and changes nothing: the\n" +
			"local commits that would be left behind, the stacks the next poll deploys again, and the two commit ids to\n" +
			"pass back. With both, it saves the local commits under a ref of its own, " + gitrepo.KeptRefPrefix + "<time>, and\n" +
			"moves the branch to the remote commit with 'git reset --keep': changes that are not committed stay, and git\n" +
			"refuses when one would be overwritten. The ref keeps every local commit, also a deploy commit, until you delete\n" +
			"it by hand; 'qhost source log' lists the refs. When the branch or the remote moved since the preview, nothing is\n" +
			"changed. It refuses while a run is active, when a stack it touches or deploys again has local changes (see\n" +
			"'qhost source changes'), and while a merge, rebase or cherry-pick is open: abort it first. The poll then deploys\n" +
			"what changed. --undo <ref> --head <commit> moves the branch back to the kept ref as long as it is still at the\n" +
			"remote commit that --head names; the ref stays. Run it with sudo; --output json gives the result as data.\n\n" +
			wrapHelp(changesNote),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("source follow-remote takes exactly one argument, the id or path of the stack folder",
					"Run 'qhost source follow-remote <id|path>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := checkFollowFlags(head, remote, undo); err != nil {
				return err
			}
			path, err := routeSource(c, state, engine, args[0])
			if err != nil {
				return err
			}
			if undo != "" {
				var res control.SourceFollowUndoResult
				a := control.SourceFollowUndoArgs{Path: path, Ref: undo, Head: head}
				if err := credentialCall(c, state, control.SourceFollowUndoCommand, a, &res); err != nil {
					return err
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "path", Value: res.Path}, {Name: "undone", Value: res.Ref}}})
			}
			var res control.SourceFollowRemoteResult
			a := control.SourceFollowRemoteArgs{Path: path, Head: head, Remote: remote}
			if err := credentialCall(c, state, control.SourceFollowRemoteCommand, a, &res); err != nil {
				return err
			}
			if !res.Followed && !structuredFormat(program.Format()) {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "Nothing was changed. To follow the remote, run: sudo qhost source follow-remote %s --head %s --remote %s\n",
					args[0], res.Head, res.Remote)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), followFields(program.Format(), res))
		},
	}
	cmd.Flags().StringVar(&head, "head", "", "the full commit id of the branch the preview showed")
	cmd.Flags().StringVar(&remote, "remote", "", "the full commit id of the remote branch the preview showed")
	cmd.Flags().StringVar(&undo, "undo", "", "take a follow back: the kept ref that 'qhost source log' lists (with --head)")
	addEngineFlag(cmd, &engine, folderEngineUsage, folderEngineNote)
	return cmd
}

// checkFollowFlags accepts no flags (the preview), --head with --remote (the follow) and --undo with --head.
func checkFollowFlags(head, remote, undo string) error {
	for flag, id := range map[string]string{"--head": head, "--remote": remote} {
		if id != "" && !followCommitRe.MatchString(id) {
			return usageFailure(flag+" must be a full commit id", "Copy it from the preview.")
		}
	}
	switch {
	case undo != "" && (head == "" || remote != ""):
		return usageFailure("--undo takes --head and no --remote", "Run 'qhost source follow-remote <id|path> --undo <ref> --head <commit>'.")
	case undo == "" && (head == "") != (remote == ""):
		return usageFailure("--head and --remote go together", "Run the command without them for the preview, then pass both.")
	}
	return nil
}

func followFields(format output.Format, res control.SourceFollowRemoteResult) output.Object {
	if res.Commits == nil {
		res.Commits = []control.SourceFollowCommit{}
	}
	if res.Redeploy == nil {
		res.Redeploy = []string{}
	}
	fields := []output.Field{{Name: "path", Value: res.Path}, {Name: "head", Value: res.Head}, {Name: "remote", Value: res.Remote},
		{Name: "followed", Value: res.Followed}}
	if res.Ref != "" {
		fields = append(fields, output.Field{Name: "ref", Value: res.Ref})
	}
	if structuredFormat(format) {
		fields = append(fields, output.Field{Name: "commits", Value: structured(format, res.Commits)},
			output.Field{Name: "redeploy", Value: structured(format, res.Redeploy)})
		if res.Truncated {
			fields = append(fields, output.Field{Name: "truncated", Value: true})
		}
		return output.Object{Fields: fields}
	}
	for i, cm := range res.Commits {
		p := fmt.Sprintf("local.%d.", i+1)
		fields = append(fields, output.Field{Name: p + "commit", Value: shortCommit(cm.ID)}, output.Field{Name: p + "author", Value: cm.Author},
			output.Field{Name: p + "subject", Value: cm.Subject})
	}
	for i, name := range res.Redeploy {
		fields = append(fields, output.Field{Name: fmt.Sprintf("redeploy.%d", i+1), Value: name})
	}
	if res.Truncated {
		fields = append(fields, output.Field{Name: "truncated", Value: true})
	}
	return output.Object{Fields: fields}
}
