package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// programCheckCommand is the command the unit starts.
const programCheckCommand = "program-check"

// programCheckHost is the root in front of the units of the comparison and the systemctl of the host; tests replace it.
var programCheckHost = func() (root string, env pkgmgr.Env) { return "", pkgmgr.SystemEnv() }

func newProgramCheckCommand() *cobra.Command {
	return &cobra.Command{
		Use:    programCheckCommand,
		Short:  "Compare the installed programs with their packages and write the result",
		Hidden: true,
		Long: "program-check is what " + programcheck.ServiceUnit + " starts as root, once a day and with\n" +
			"'sudo qhost host security check'. It compares the programs, libraries and kernel modules of the host with the\n" +
			"checksums of their packages (dpkg --verify or rpm -Va), waits while packages are being installed and starts again\n" +
			"when they change meanwhile. It changes nothing on the host. It writes " + programcheck.ResultPath + ",\n" +
			"which the host service reads: the time and the outcome of the run and the path, the package and the checksum of each\n" +
			"program that differs. It ends after an hour at the latest. A run that did not get through says so in the result and\n" +
			"ends with an error, unless it was stopped or the host has no package manager that qhost knows. Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot(programCheckCommand); err != nil {
				return err
			}
			gid, err := hostGroup()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			return programcheck.NewCheck(pkgmgr.SystemEnv(), programCheckTool, gid, os.Stderr).Run(ctx)
		},
	}
}

// programCheckTool runs dpkg or rpm. The unit has NoNewPrivileges, with which SELinux refuses rpm its own domain and logs that.
func programCheckTool(ctx context.Context, name string, args ...string) ([]byte, []byte, int, error) {
	name, args = selinux.Host{}.KeepDomain(name, args)
	return pkgmgr.RunVerifyTool(ctx, name, args...)
}

// programCheckAnswers say what 'host security check' found and did, by what the unit did before.
var programCheckAnswers = map[programcheck.State][2]string{
	programcheck.Idle:    {"started", "it runs in the background, after any other heavy task of the host and any installation of packages"},
	programcheck.Waiting: {"waiting", "it was started already and waits for its turn among the heavy tasks of the host"},
	programcheck.Running: {"running", "it runs already, or waits for the end of an installation of packages"},
}

func newHostSecurityCheckCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Compare the installed programs with their packages now (needs root)",
		Long: "check starts " + programcheck.ServiceUnit + ", which compares the programs, libraries and kernel modules of\n" +
			"the host with the checksums of their packages. The same service runs once a day, a while after the updates of the\n" +
			"schedule. It never runs beside a backup, a deployment in the maintenance window or the updates of the host and waits\n" +
			"for them. check does not wait for the end. The state it prints is started, waiting when a run was started before and\n" +
			"waits for its turn, or running when one is under way; then no second one is started.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("host security check"); err != nil {
				return err
			}
			_, env := programCheckHost()
			state, err := programcheck.Start(c.Context(), func(ctx context.Context, args ...string) ([]byte, error) { return env.Run(ctx, "systemctl", args...) }, programcheck.ServiceUnit)
			if err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: "the comparison of the installed programs was not started: " + err.Error(), Cause: err,
					NextStep: "Run 'sudo qhost doctor' if the unit is missing, or read 'systemctl status " + programcheck.ServiceUnit + "'."}
			}
			answer := programCheckAnswers[state]
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "state", Value: answer[0]}, {Name: "note", Value: answer[1]}}})
		},
	}
}

// rescheduleProgramCheck moves the timer of the comparison of the installed programs to its time in s; without the timer
// nothing changes.
func rescheduleProgramCheck(ctx context.Context, s schedule.Schedule) (attempted bool, err error) {
	return retime(ctx, s, programcheck.TimerPath, programcheck.TimerUnit, deploysetup.ProgramCheckTimer)
}

// retime moves the timer at path, whose content comes from the schedule, and does nothing without it.
func retime(ctx context.Context, s schedule.Schedule, path, unit string, timer func(schedule.Schedule) (content, calendar string, err error)) (attempted bool, err error) {
	root, env := programCheckHost()
	if _, err := os.Lstat(root + path); err != nil {
		return false, nil
	}
	content, calendar, err := timer(s)
	if err != nil {
		return false, err
	}
	return true, hostchange.Retime(ctx, env, root+path, content, unit, calendar)
}
