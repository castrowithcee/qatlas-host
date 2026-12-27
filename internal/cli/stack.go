package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// newStackCommand groups every command that concerns a stack, so the top level keeps only host commands.
func newStackCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "stack",
		Short: "List, check, configure, deploy, update, roll back, hold, start, stop, back up, create data directories, keep the secrets and remove the stacks of the host",
		Long: "The stack commands act on the stacks of the bound stacks repository through the running service.\n" +
			"Run 'qhost stack <command> --help' for one command.",
	}
	group.AddCommand(newStacksCommand(program, state), newStackLimitsCommand(program, state), newStackHeldCommand(program, state),
		newStackAdmitCommand(program, state), newCheckCommand(program, state), newDeployCommand(program, state),
		newUpdateCommand(program, state), newPromoteCommand(program, state), newRollbackCommand(program, state), newUpdatesCommand(program, state), newChangelogCommand(program, state),
		newRunsCommand(program, state), newLogCommand(program, state), newCancelCommand(program, state), newResumeCommand(program, state),
		newBackupCommand(program, state), newPauseCommand(program, state), newUnpauseCommand(program, state),
		newPinCommand(program, state), newUnpinCommand(program, state), newSecretCommand(program, state, secrets),
		newStackActionCommand(program, state, "start"), newStackActionCommand(program, state, "stop"),
		newStackActionCommand(program, state, "restart"), newDatadirCommand(program, state), newSettingsCommand(program, state),
		newSizeCommand(program, state), newMoveCheckCommand(program, state), newNetworkCommand(program, state), newStackExportCommand(program, secrets), newStackImportCommand(program, secrets), newStackHandoverCommand(program, state), newStackRemoveCommand(program, state))
	return group
}
