package cli

import (
	"fmt"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const rolloutLong = "rollout commits the chosen groups of changes one after the other and waits for the run of every stack of a\n" +
	"group before the next one starts. Each argument is <folder>:<stack>, with an optional @<state> that the output of\n" +
	"'qhost source changes' shows for the group: <folder> is the id or the absolute path of a bound stack folder, the split is\n" +
	"at the last colon, and a <folder>: without a stack means the files of the folder that belong to no stack. A stack that\n" +
	"shares a changed file with others stands for the whole group, and a group named twice counts once. One process does\n" +
	"all of it, so sudo is asked once.\n\n" +
	"Each group is read again right before its commit. When it is gone, has other stacks, differs from the given state or\n" +
	"is not ready, it is not started and the reason says why; so does a group after an earlier commit of the same folder\n" +
	"failed to push. Otherwise one commit of exactly its files is made and pushed as 'qhost source commit' does, never\n" +
	"forced, and the run of each of its stacks is waited for. A stack that fails is rolled back as always, and the next\n" +
	"group goes on. A refused push stops the later groups of its folder, not of other folders. A group without a stack,\n" +
	"and a stack the commit changes nothing to deploy for, such as only its settings, succeeds with its commit.\n\n" +
	"The result of each group is succeeded, rolled back, not ready (the stack runs but its check stays red), failed,\n" +
	"rollback failed, committed, no run (the commit is made and the service starts none, with the reason, such as a paused or\n" +
	"stopped stack), unknown, interrupted or not started. The command ends with 1 unless every group succeeded, and the\n" +
	"output is complete anyway: per group the folder, engine, stacks, files, commit, result, reason and the run of each\n" +
	"stack. The progress goes to standard error, as JSON lines with --progress json. At a terminal it names the groups and\n" +
	"asks first (default no); without a terminal it refuses unless --yes is given (with --agent, --yes is always needed).\n" +
	"Run it with sudo; --output json gives the result as data."

var stateRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// rolloutItem is one argument of the command line.
type rolloutItem struct{ folder, stack, state string }

// parseRolloutArg splits <folder>:<stack>[@<state>] at the last colon.
func parseRolloutArg(arg string) (rolloutItem, error) {
	bad := func(why string) (rolloutItem, error) {
		return rolloutItem{}, usageFailure(fmt.Sprintf("%q is not <folder>:<stack>[@<state>]: %s", arg, why),
			"Name each group as the id or absolute path of the folder, a colon and the stack, empty for the files of no stack.")
	}
	i := strings.LastIndex(arg, ":")
	if i <= 0 {
		return bad("the folder or the colon is missing")
	}
	item := rolloutItem{folder: arg[:i]}
	item.stack, item.state, _ = strings.Cut(arg[i+1:], "@")
	if strings.Contains(item.folder, "/") && (!filepath.IsAbs(item.folder) || filepath.Clean(item.folder) != item.folder) {
		return bad("a folder path must be absolute and clean")
	}
	if item.state != "" && !stateRe.MatchString(item.state) {
		return bad("the state is the 64 hexadecimal characters of 'qhost source changes'")
	}
	return item, nil
}

func newSourceRolloutCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine, progress string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "rollout <folder>:<stack>[@<state>]... [--yes]",
		Short: "Commit chosen groups of changes one after the other and wait for each run",
		Long:  rolloutLong + "\n\n" + wrapHelp(changesNote),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageFailure("source rollout needs at least one <folder>:<stack>", "Run 'qhost source rollout <folder>:<stack>...'.")
			}
			if progress != "text" && progress != "json" {
				return usageFailure("--progress is text or json", "Run 'qhost source rollout ... --progress json'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			items := make([]rolloutItem, len(args))
			for i, a := range args {
				var err error
				if items[i], err = parseRolloutArg(a); err != nil {
					return err
				}
			}
			replies, err := askChanges(c, state, engine)
			if err != nil {
				return err
			}
			plan, err := planRollout(items, replies)
			if err != nil {
				return err
			}
			question := "Commit " + rolloutQuestion(plan) + " one after the other, push and roll each out?"
			return gate.Run(cobracli.Request{Question: question}, func() error {
				return runRollout(c, program, state, plan, progress == "json")
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.Flags().StringVar(&progress, "progress", "text", "the progress on standard error: text or json lines")
	addEngineFlag(cmd, &engine, folderEngineUsage, folderEngineNote)
	return cmd
}

func rolloutQuestion(plan []rolloutEntry) string {
	parts := make([]string, len(plan))
	for i, e := range plan {
		stacks := strings.Join(e.stacks, "+")
		if stacks == "" {
			stacks = "files without a stack"
		}
		parts[i] = fmt.Sprintf("%s in %s (%s)", stacks, e.path, strings.Join(e.files, ", "))
	}
	return fmt.Sprintf("%d group(s): %s.", len(plan), strings.Join(parts, "; "))
}

// planRollout finds the folder and the group of each item in the first reading. A group named twice, also
// through another stack of it, is planned once.
func planRollout(items []rolloutItem, replies []engineReply[control.SourceChangesAllResult]) ([]rolloutEntry, error) {
	var plan []rolloutEntry
	for _, it := range items {
		t, f, err := findRolloutFolder(it.folder, replies)
		if err != nil {
			return nil, err
		}
		e := rolloutEntry{target: t, id: f.ID, path: f.Path, state: it.state, missing: true, stacks: []string{}}
		if it.stack != "" {
			e.stacks = []string{it.stack}
		}
		for _, g := range f.Groups {
			if (it.stack == "" && len(g.Stacks) == 0) || (it.stack != "" && slices.Contains(g.Stacks, it.stack)) {
				e.stacks, e.files, e.missing = append([]string{}, g.Stacks...), fileList(g), false
			}
		}
		same := func(p rolloutEntry) bool { return p.key() == e.key() && slices.Equal(p.stacks, e.stacks) }
		if i := slices.IndexFunc(plan, same); i >= 0 {
			if plan[i].state == "" {
				plan[i].state = e.state
			}
			continue
		}
		plan = append(plan, e)
	}
	return plan, nil
}

// findRolloutFolder finds the bound folder named by id or path among the engines that answered.
func findRolloutFolder(ref string, replies []engineReply[control.SourceChangesAllResult]) (engineTarget, control.SourceFolderChanges, error) {
	var found []control.SourceFolderChanges
	var targets []engineTarget
	var shown []string
	for _, r := range replies {
		for _, f := range r.value.Folders {
			if f.Path == ref || f.ID == ref {
				found, targets, shown = append(found, f), append(targets, r.target), append(shown, f.Path+" ("+r.target.id()+")")
			}
		}
	}
	switch len(found) {
	case 1:
		return targets[0], found[0], nil
	case 0:
		return engineTarget{}, control.SourceFolderChanges{}, usageFailure(
			fmt.Sprintf("%q is neither the absolute path of a bound stack folder nor the id of one", ref),
			"List the bound sources with 'qhost source list' and pass an id or an absolute path.")
	}
	return engineTarget{}, control.SourceFolderChanges{}, usageFailure(
		fmt.Sprintf("the source id %s is held by several engines: %s", ref, strings.Join(shown, ", ")),
		"Pass the absolute path of the stack folder you mean.")
}

// runRollout works the plan, prints the result in full and ends with a failure unless every group succeeded.
func runRollout(c *cobra.Command, program *cobracli.Program, state *notRunning, plan []rolloutEntry, jsonProgress bool) error {
	ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	r := &rolloutRunner{ctx: ctx, state: state, sudoUID: uint32(changeEnv.sudoUID()), halted: map[string]string{},
		progress: progressWriter(c.ErrOrStderr(), jsonProgress, len(plan))}
	groups := make([]rolloutGroup, len(plan))
	bad := 0
	for i, e := range plan {
		if groups[i] = r.group(i, e); groups[i].Result != rolloutSucceeded {
			bad++
		}
	}
	if err := output.Encode(c.OutOrStdout(), program.Format(), rolloutResult(program.Format(), groups)); err != nil {
		return err
	}
	if bad > 0 {
		return &cli.Failure{Code: output.CodeRuntime, Message: fmt.Sprintf("%d of %d group(s) did not succeed", bad, len(plan)),
			NextStep: "Read the result of each group, and 'qhost stack runs <stack>' for a run."}
	}
	return nil
}
