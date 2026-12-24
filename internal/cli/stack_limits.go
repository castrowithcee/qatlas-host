package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// limitsEngineNote is the note of --engine: every deploy service has limits of its own.
const limitsEngineNote = "Every deploy service has its own limits. The command reaches " + instanceRule

func newStackLimitsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "limits",
		Short: "Show or set the limits for the stacks that Git brings in",
		Long: "Two limits protect the host against a repository that brings in too many stacks: max-stacks bounds the\n" +
			"stacks of one deploy service over all its sources (default 256), max-new the new stacks a poll finds together\n" +
			"with those still held back (default 10). When the new stacks of a poll go over one of them, none of them\n" +
			"starts until a person decides ('qhost stack held', 'qhost stack admit' or a higher limit). Known stacks keep\n" +
			"running and stay listed. What a person confirms, such as binding a source, taking over or importing a stack,\n" +
			"installing a container recipe or deploying a stack by hand, may go over a limit.",
	}
	group.AddCommand(newStackLimitsShow(program, state), newStackLimitsSet(program, state))
	return group
}

func stackLimitsObject(r control.StackLimitsResult) output.Object {
	return output.Object{Fields: []output.Field{
		{Name: "max_stacks", Value: r.MaxStacks}, {Name: "max_new", Value: r.MaxNew}, {Name: "highest", Value: r.Highest},
		{Name: "known", Value: r.Known}, {Name: "held", Value: r.Held}, {Name: "starts", Value: r.Starts}, {Name: "left", Value: r.Left},
	}}
}

func newStackLimitsShow(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show the limits and how many stacks are known and held back",
		Long: "show shows max_stacks and max_new, the highest value either can be set to, how many stacks the deploy\n" +
			"service knows (known) and holds back (held), and how many of those start at the next poll with these limits\n" +
			"(starts) or stay held back (left). It needs no sudo for an administrator in the group qhost.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			var res control.StackLimitsResult
			if err := remoteCall(c, state, remoteCallLimit, control.StackLimitsShowCommand, nil, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), stackLimitsObject(res))
		},
	}
	addEngineFlag(cmd, &engine, instanceEngineUsage, limitsEngineNote)
	return cmd
}

func newStackLimitsSet(program *cobracli.Program, state *notRunning) *cobra.Command {
	var maxStacks, maxNew int
	var engine string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "set [--max-stacks <n>] [--max-new <n>] [--yes]",
		Short: "Set the limits for the stacks that Git brings in (needs root)",
		Long: "set changes one or both limits of 'qhost stack limits'; a limit that is not given keeps its value. It asks\n" +
			"first (default no) and says how many of the stacks held back start afterwards; without a terminal it refuses\n" +
			"unless --yes is given. Held stacks start at the next poll once no limit is reached any more.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var a control.StackLimitsSetArgs
			if c.Flags().Changed("max-stacks") {
				a.MaxStacks = &maxStacks
			}
			if c.Flags().Changed("max-new") {
				a.MaxNew = &maxNew
			}
			if a.MaxStacks == nil && a.MaxNew == nil {
				return usageFailure("name at least one limit", "Give --max-stacks or --max-new.")
			}
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			var next control.StackLimitsResult
			if err := remoteCall(c, state, remoteCallLimit, control.StackLimitsShowCommand,
				control.StackLimitsShowArgs{MaxStacks: a.MaxStacks, MaxNew: a.MaxNew}, &next); err != nil {
				return err
			}
			return gate.Run(cobracli.Request{Question: limitsQuestion(next)}, func() error {
				var res control.StackLimitsResult
				if err := remoteCall(c, state, remoteCallLimit, control.StackLimitsSetCommand, a, &res); err != nil {
					return err
				}
				return output.Encode(c.OutOrStdout(), program.Format(), stackLimitsObject(res))
			})
		},
	}
	cmd.Flags().IntVar(&maxStacks, "max-stacks", 0, "most stacks of the deploy service over all sources")
	cmd.Flags().IntVar(&maxNew, "max-new", 0, "most new stacks at once")
	addEngineFlag(cmd, &engine, instanceEngineUsage, limitsEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func limitsQuestion(r control.StackLimitsResult) string {
	question := fmt.Sprintf("Set the limits to max-stacks %d and max-new %d? ", r.MaxStacks, r.MaxNew)
	if r.Held == 0 {
		return question + "No stack is held back now."
	}
	return question + fmt.Sprintf("Of the %s held back, %d start afterwards and %d stay held back.", newStackCount(r.Held), r.Starts, r.Left)
}
