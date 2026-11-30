package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const holdNote = "It is kept in the service's own state, survives a restart and is shown by 'qhost status'. It has nothing\n" +
	"to do with the pause 'qhost stack resume' clears after a failed rollback. Repeating the command changes nothing. Run it with sudo."

func newPauseCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return newHoldCommand(program, state, "pause", control.PauseCommand, "Keep the maintenance window from running a stack",
		"pause keeps the maintenance window from starting any run of the stack. Manual runs ('qhost stack deploy',\n"+
			"'qhost stack update') and the deployment of new commits of the stacks repository are not affected. "+holdNote)
}

func newUnpauseCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return newHoldCommand(program, state, "unpause", control.UnpauseCommand, "Let the maintenance window run a stack again",
		"unpause lifts what 'qhost stack pause' set, so the maintenance window may run the stack again. "+holdNote)
}

func newPinCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return newHoldCommand(program, state, "pin", control.PinCommand, "Hold the image versions of a stack",
		"pin holds the image versions of the stack: the maintenance window never changes them, and 'qhost stack update'\n"+
			"refuses the stack until it is unpinned. New commits of the stacks repository are still deployed. "+holdNote)
}

func newUnpinCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return newHoldCommand(program, state, "unpin", control.UnpinCommand, "Release the image versions of a stack",
		"unpin lifts what 'qhost stack pin' set, so the maintenance window and 'qhost stack update' may change the image\n"+
			"versions of the stack again. "+holdNote)
}

func newHoldCommand(program *cobracli.Program, state *notRunning, name, command, short, long string) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   name + " <stack>",
		Short: short,
		Long:  long,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			var res control.HoldResult
			if err := credentialCall(c, state, command, control.HoldArgs{Stack: args[0]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "stack", Value: res.Stack}, {Name: "active", Value: res.Active}, {Name: "changed", Value: res.Changed},
			}})
		},
	}
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	return cmd
}
