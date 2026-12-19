package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// newBackupInEngineCommand is the process that the restore of a stack starts in the user namespace of a rootless engine
// (ownermap.Run). It has only the rights of that engine.
func newBackupInEngineCommand() *cobra.Command {
	return &cobra.Command{
		Use:    ownermap.HelperCommand[1] + " <step> <folder>...",
		Short:  "Write or remove data with the rights of a rootless engine; a step of 'restore-stack' and 'stack import'",
		Hidden: true,
		Long: "in-engine is the step of 'qhost backup restore-stack', 'import-stack' and 'qhost stack import' that qhost starts\n" +
			"inside the user namespace of a rootless engine, with no right beyond it. place empties a folder and fills it from\n" +
			"standard input, clear removes folders, strip empties them but for .git and .qatlas, withdraw renames them, prune\n" +
			"removes empty ones, and check only tells whether place could work on them. No link in the path of a folder is\n" +
			"followed. Outside of such a namespace it refuses; it is no command for a person.",
		Args: cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := ownermap.Serve(args[0], args[1:], stdinStream()); err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err, NextStep: "Read the error of the command that started this step."}
			}
			return nil
		},
	}
}
