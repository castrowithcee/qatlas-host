// Package cli defines the command surface of the qhost binary. Commands stay thin adapters: they parse
// options, hand typed results to the encoders, and leave errors and exit codes to the kit.
package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/buildinfo"
	"github.com/castrowithcee/qatlas-host/internal/helptopics"
)

// version is that of the release build; tests replace it.
var version = buildinfo.Version

// Run executes the command line against the given streams and returns the process exit code. It never
// terminates the process, so callers and tests share the same path.
func Run(args []string, stdout, stderr io.Writer) int {
	_, program, state, err := newRoot()
	if err != nil {
		return cli.ExitRuntime
	}
	if _, _, ok := terminalStreams(stdout); ok && len(args) == 0 {
		args = []string{"tui"}
	}
	code := program.Execute(args, stdout, stderr)
	if code == cli.ExitRuntime && state.seen {
		return ExitServiceNotRunning
	}
	if code == cli.ExitRuntime && state.notReady {
		return ExitNotReady
	}
	return code
}

// newRoot builds the full command tree. Only host commands sit at the top level; every command that
// concerns a stack lives under "stack".
func newRoot() (*cobra.Command, *cobracli.Program, *notRunning, error) {
	root := &cobra.Command{
		Use:   "qhost",
		Short: "Platform of modules for a Linux host: host administration and Docker stack deployment",
		Long: "qhost is a platform of modules that runs as a service on a Linux host: host administration, and the\n" +
			"deployment of its Docker stacks from a stacks repository, which keeps them rolled out and up to date.",
		// At a terminal Run starts the interface instead, so the help shows only where no terminal is.
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
		// The one place where a root client repairs a bound stack folder that lacks its grant.
		PersistentPreRun: func(c *cobra.Command, _ []string) { repairBoundFolder(c) },
	}
	secrets := &redact.Redactor{}
	program, err := cobracli.New(root, cobracli.Options{Version: version, Topics: helptopics.All(), Redactor: secrets, AgentHelp: agentHelp})
	if err != nil {
		return nil, nil, nil, err
	}
	agentRun = program.Agent
	state := &notRunning{}
	root.AddCommand(newVersionCommand(program), newRunCommand(), newStatusCommand(program, state),
		newKeyCommand(program, state, secrets), newRepoCommand(program, state), newSourceCommand(program, state), newStackCommand(program, state, secrets),
		newWindowCommand(program, state), newScheduleCommand(program), newAreaCommand(program), newProfileCommand(program, state, secrets), newCredentialCommand(program, state, secrets), newNotifyCommand(program, state, secrets), newVaultCommand(program, state, secrets), newProposalCommand(program, state, secrets),
		newTUICommand(), newSelfUpdateCommand(program), newDeployServiceCommand(program), newHookServiceCommand(program), newHookCommand(program, state),
		newContainerCommand(program, state), newGrantCommand(program, state), newServiceCommand(program, state), newAuditCommand(program, state), newLogsCommand(program), newStorageCommand(program, state), newHostCommand(program, state, secrets), newSecurityCommand(program), newSoftwareCommand(program, state, secrets), newRouteCommand(program, state, secrets), newVPNCommand(program, secrets), newNetShowCommand(program, secrets), newHostBackupCommand(program, state, secrets), newDiagnoseCommand(program, secrets),
		newUninstallCommand(program), newSetupCommand(program), newHeavyCommand(), newManpageCommand(program), newAgentGuideCommand(), newRootHelperCommand(), newProgramCheckCommand(), newFileCheckCommand(), newStationRunnerCommand(), newBreakInReactionCommand(),
		newControlCommand(program, state, secrets), newMCPCommand(program, secrets))
	doctorCmd, err := newDoctorCommand(program, secrets)
	if err != nil {
		return nil, nil, nil, err
	}
	root.AddCommand(doctorCmd)
	applyShortHelp(root)
	useUserInstallation(program, root)
	addYesFlags(program, root)
	addAgentRootGuard(program, root)
	return root, program, state, nil
}

func newVersionCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version of qhost",
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(),
				output.Object{Fields: []output.Field{{Name: "version", Value: version}}})
		},
	}
}
