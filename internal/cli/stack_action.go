package cli

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

var stackActionCommands = map[string]string{
	"start": control.StackStartCommand, "stop": control.StackStopCommand, "restart": control.StackRestartCommand,
}

var stackActionLong = map[string]string{
	"start": "start starts the containers of the stack, clears the stopped mark and runs the stack's check.\n" +
		"Missing containers and networks are created from the last rollout, without an update or a backup. Existing\n" +
		"containers are not recreated, except when a network of the stopped stack is gone: they cannot start without\n" +
		"it. The command then asks once more and creates network and containers anew from the last rollout; volumes and\n" +
		"data stay. --yes does not answer that question, --recreate does. A stack that was never deployed fails, and\n" +
		"so does one with missing containers or a missing network that the repository has changed since: deploy it\n" +
		"with 'qhost stack deploy'.",
	"stop": "stop stops the containers of the stack without removing them and sets the stopped mark: new commits\n" +
		"of the stacks repository, the maintenance window and updates leave the stack stopped, and 'qhost status'\n" +
		"and 'qhost stack list' show it. Only 'qhost stack start' clears the mark. A stop or removal of containers\n" +
		"outside qhost is taken as wanted as well, see 'qhost help containers'.",
	"restart": "restart restarts the containers of the stack and runs the stack's check. A stack that is stopped,\n" +
		"through qhost or as a whole outside it, is refused: use start.",
}

func newStackActionCommand(program *cobracli.Program, state *notRunning, verb string) *cobra.Command {
	var gate *cobracli.Gate
	var engine string
	var recreate bool
	cmd := &cobra.Command{
		Use:   verb + " <stack>" + map[string]string{"start": " [--recreate]"}[verb] + " [--yes]",
		Short: map[string]string{"start": "Start a stopped stack", "stop": "Stop a stack and keep it stopped", "restart": "Restart a stack"}[verb],
		Long: stackActionLong[verb] + "\n\nThe command is refused while a run of the stack is active. At a terminal it asks first (default no);\n" +
			"without a terminal it refuses unless --yes is given (with --agent, --yes is always needed). Run it with\n" +
			"sudo; a restart also runs without sudo when a grant for stack.restart covers the stack. See 'qhost help\n" +
			"containers' and 'qhost help grants'. While the observation after an update runs, the question first\n" +
			"says when it ends and what the action does to it: stop turns off the monitoring and with it the\n" +
			"automatic return, restart interrupts a data migration that still runs.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			question := strings.ToUpper(verb[:1]) + verb[1:] + " stack " + args[0] + "?"
			if verb == "stop" {
				question = "Stop stack " + args[0] + " and keep it stopped until it is started?"
			}
			question = withObserveNotice(c, question, verb, args[0])
			return gate.Run(cobracli.Request{Question: question}, func() error {
				res, err := callStackAction(c, program, state, verb, args[0], recreate)
				if err != nil {
					return err
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "stack", Value: res.Stack}, {Name: "action", Value: res.Action}, {Name: "stopped", Value: res.Stopped},
				}})
			})
		},
	}
	if verb == "start" {
		cmd.Flags().BoolVar(&recreate, "recreate", false, "create network and containers anew when a network of the stopped stack is gone; volumes stay")
	}
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

// callStackAction runs the action; a start that needs new containers asks for them at a terminal.
func callStackAction(c *cobra.Command, program *cobracli.Program, state *notRunning, verb, stack string, recreate bool) (res control.StackActionResult, err error) {
	act := func(recreate bool) error {
		return callFor(c.Context(), control.StackActionTimeout, targetOf(c.Context()).endpoint(), stackActionCommands[verb],
			control.StackActionArgs{Stack: stack, Recreate: recreate}, &res)
	}
	err = askedToRecreate(act, recreate, func() error {
		if yes, _ := c.Flags().GetBool("yes"); yes || program.Agent() || !cli.Interactive() {
			return errNotAsked
		}
		return cli.ConfirmRequest(cli.Confirmation{Question: "A network of the stack " + stack + " is gone, so its containers cannot " +
			"start again. Create network and containers anew from the last rollout? Volumes and data stay."})
	})
	if errors.Is(err, client.ErrNotRunning) {
		state.seen = true
	}
	var declined *cli.Failure
	if err == nil || errors.As(err, &declined) {
		return res, err
	}
	return res, targetFailure(c.Context(), err)
}

// errNotAsked is the answer of a question that nobody could be asked.
var errNotAsked = errors.New("nobody was asked")

// askedToRecreate calls act and, when it answers that the containers have to be created anew, once more with that
// allowed, but only after ask agreed. With errNotAsked the refusal stays, which names --recreate.
func askedToRecreate(act func(recreate bool) error, recreate bool, ask func() error) error {
	err := act(recreate)
	var refused *control.Error
	if !errors.As(err, &refused) || refused.Code != control.CodeStartRecreates {
		return err
	}
	if answer := ask(); errors.Is(answer, errNotAsked) {
		return err
	} else if answer != nil {
		return answer
	}
	return act(true)
}
