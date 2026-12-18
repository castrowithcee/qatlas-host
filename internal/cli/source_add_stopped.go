package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// stoppedFlag is the option of 'source add' that binds the folder with its stacks stopped.
const stoppedFlag = "stopped"

func addStoppedFlag(cmd *cobra.Command) {
	cmd.Flags().Bool(stoppedFlag, false, "bind the folder with its stacks stopped, so that none starts before its data is restored")
}

// stacksStopped reports --stopped; a command without the option binds the folder as before.
func stacksStopped(c *cobra.Command) bool {
	on, err := c.Flags().GetBool(stoppedFlag)
	return err == nil && on
}

// noteStopped says on standard error how the stacks that were bound stopped start.
func noteStopped(c *cobra.Command) {
	if stacksStopped(c) {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "The stacks of the folder stay stopped: bring the data of one back with 'qhost backup restore-stack' or "+
			"'qhost backup import-stack', which starts it, or start one as it is with 'qhost stack deploy <stack>'.")
	}
}
