package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
)

// newSoftwareAsUserCommand is the process that a recipe with a release starts with the rights of the user whose home has
// the tool (toolrelease.Run).
func newSoftwareAsUserCommand() *cobra.Command {
	return &cobra.Command{
		Use:    toolrelease.HelperCommand[1],
		Short:  "Look for, write or remove the files of a tool as its user; a step of 'software install' and 'remove'",
		Hidden: true,
		Long: "as-user is the step of 'qhost software install', 'remove' and 'take-over' that qhost starts as the user whose home\n" +
			"has the tool of a recipe, with no right beyond those of this user. It reads the job, and for an install the archive\n" +
			"that qhost verified, on standard input and prints what is there of the tool as JSON. It is no command for a person.",
		Args: cobra.NoArgs,
		// The user of the tool need not be an administrator, unlike the caller of the other commands.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		RunE: func(c *cobra.Command, _ []string) error {
			if err := toolrelease.ServeInput(c.Context(), stdinStream(), c.OutOrStdout()); err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err, NextStep: "Read the error of the command that started this step."}
			}
			return nil
		},
	}
}
