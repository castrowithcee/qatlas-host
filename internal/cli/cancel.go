package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newCancelCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "cancel <stack> [--yes]",
		Short: "End the run of a stack that waits for its turn or works",
		Long: "cancel ends the run of the stack that waits for its turn or works, and the later steps of an update. It returns\n" +
			"at once and does not wait for the end: follow it with 'qhost stack runs <stack>' and 'qhost stack log <run>'.\n" +
			"The run ends with the reason 'cancelled'. A run still in line, or one that is checking the data directories or\n" +
			"pulling the images, ends failed and the stack runs unchanged. A run that got to stopping the stack or further\n" +
			"is rolled back as after a failure: the data is restored from the run's backup where there is one, and a commit\n" +
			"that puts the stack folder back to its deployed state is pushed. The commit counts as failed, as after any\n" +
			"failure, so no automatic run starts again for it; no version is locked. Start it again with\n" +
			"'qhost stack deploy <stack>'.\n\n" +
			"A stack whose rollback runs already, or that rolls back an update under observation, refuses: a rollback\n" +
			"always runs to its end. So does a stack with no run in progress, also when other work such as a backup holds\n" +
			"it; that work cannot be cancelled. The command asks first (default no); without a terminal it refuses\n" +
			"unless --yes is given (with --agent, --yes is always needed). Run it with sudo.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			stack := args[0]
			if err := routeStacks(c, state, engine, stack); err != nil {
				return err
			}
			question := "Cancel the run of stack " + stack + "? If the run already changed the stack, it is rolled back and its data restored from the run's backup."
			return gate.Run(cobracli.Request{Question: question}, func() error {
				var res control.CancelResult
				if err := credentialCall(c, state, control.CancelCommand, control.CancelArgs{Stack: stack}, &res); err != nil {
					return cancelFailure(err)
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "stack", Value: res.Stack}, {Name: "run", Value: res.Run}, {Name: "cancelled", Value: true},
				}})
			})
		},
	}
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

// cancelFailure gives the refusals of cancel their own next step; every other failure stays as it is.
func cancelFailure(err error) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return err
	}
	switch remote.Code {
	case control.CodeUnknownCommand:
		return &cli.Failure{Code: output.CodeRuntime, Message: "the deploy service is too old to cancel a run", Cause: err,
			NextStep: "Check that the client and the service are the same version; 'qhost status' shows the version of the service."}
	case control.CodeNoRun:
		return &cli.Failure{Code: output.CodeRuntime, Message: remote.Message, Cause: err,
			NextStep: "Check the stack with 'qhost status'; work that is not a run, such as a backup, cannot be cancelled and has to end."}
	case control.CodeRollbackRunning:
		return &cli.Failure{Code: output.CodeRuntime, Message: remote.Message, Cause: err,
			NextStep: "Wait for the rollback to end ('qhost stack runs <stack>'); a failed one pauses the stack until 'qhost stack resume'."}
	}
	return err
}
