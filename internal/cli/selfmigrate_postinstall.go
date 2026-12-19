package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice"
)

// postInstallCommand is the internal subcommand of 'qhost update' that install.sh runs after it started the service.
const postInstallCommand = "postinstall"

func newPostInstallCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:    postInstallCommand,
		Short:  "Set up the host after the installer started the service",
		Hidden: true,
		Long: "postinstall is run by install.sh as root with no arguments after it started the host service, on a fresh\n" +
			"installation and on an update with the installer. It does what 'qhost update migrate' does, with the same\n" +
			"transitions, the root helper units and the control station account, and it needs no earlier state. If a\n" +
			"transition was applied in this run, it then restarts qhost.service, because the host service opens the\n" +
			"channel of the control stations only if its directory exists at its start, and the deploy services too if the\n" +
			"run gave them their channels for the control stations. A repeated run changes nothing\n" +
			"and does not restart. Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if selfUpdate.euid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "the post-install step needs root; run with sudo",
					NextStep: "Run the same command with sudo."}
			}
			applied, err := runMigrate(c, program)
			if err != nil || len(applied) == 0 {
				return err
			}
			if err := sysservice.Restart(c.Context(), programName, selfupdate.Result{}, selfUpdate.options()...); err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Cause: err, Message: "update " + postInstallCommand + ": " + err.Error(),
					NextStep: "Run 'sudo systemctl restart " + programName + "'."}
			}
			restartForStationChannels(c.Context(), selfUpdate.root, applied, c.ErrOrStderr())
			return nil
		},
	}
}
