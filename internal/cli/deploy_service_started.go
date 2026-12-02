package cli

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"
)

func newDeployStartedCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "started",
		Short:  "Remove the account of earlier releases once the deploy service has started as root",
		Hidden: true,
		Long: "started is the step after the start of the deploy service unit (ExecStartPost=-+), which systemd runs as root\n" +
			"outside the sandbox once the service process runs; its failure does not stop the service. Where the move of an\n" +
			"older setup to root is made and the user or group qhost-deploy of that setup is left, it removes them when the\n" +
			"main process of the unit, which systemd names in MAINPID, runs as root. It neither reloads systemd nor restarts\n" +
			"the unit, and a repeat, or a host without them, changes nothing. 'sudo qhost update migrate' removes them the\n" +
			"same way after it has restarted the service. Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if deploySetup.euid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "the step after the start of the deploy service needs root",
					NextStep: "Start the service through its unit: sudo systemctl start qhost-deploy"}
			}
			if err := deployHost(deploySetup.host.Root).RemoveOldAccountAfterStart(c.Context(), c.ErrOrStderr(), os.Getenv("MAINPID")); err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Cause: err,
					Message:  "deploy-service started: the user and group qhost-deploy of the earlier setup stay: " + err.Error(),
					NextStep: "Fix the cause named in the message, then run 'sudo qhost update " + migrateCommand + "'."}
			}
			return nil
		},
	}
}
