package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	kittransition "github.com/castrowithcee/qatlas-kit/transition"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// migrateCommand is the internal subcommand of 'qhost update' that the update runs in the newly installed program.
const migrateCommand = "migrate"

// The log of the transitions and their backups lie beside the journal of the changes of the host: root-only and out
// of reach of every service, and both the update and the start step of the deploy service run as root.
const (
	transitionLog     = "/var/lib/qhost-host/transitions/log.json"
	transitionBackups = "/var/lib/qhost-host/transitions/backups"
)

// transition is one step of a release for hosts that ran an earlier one. done reports whether the host already
// has it, apply makes it; root is prepended to every host path and empty in production. A step changes only what
// belongs to it and follows no links. paths, if set, returns the host paths apply may change, which are backed up
// with their contents, and those below which it changes only owners and permissions, which are backed up without;
// apply takes back anything else it changes through onUndo.
type transition struct {
	name  string
	done  func(ctx context.Context, root string) (bool, error)
	apply func(ctx context.Context, root string) error
	paths func(ctx context.Context, root string) (paths, metadata []string)
}

// runTransitions runs the steps of list through the transition package: every step the log does not name and the
// host does not have yet is backed up and applied in order, each is reported on report, and the first failure takes
// back every step of the run. It returns the names of the steps it applied. A step reports its own lines on
// reportOf(ctx).
func runTransitions(ctx context.Context, root string, list []transition, report io.Writer) ([]string, error) {
	ctx = context.WithValue(ctx, reportKey{}, report)
	var applied []string
	register := make([]kittransition.Transition, len(list))
	for i, t := range list {
		undo := &undoList{}
		register[i] = kittransition.Transition{
			ID:   t.name,
			Done: func(ctx context.Context, _ kittransition.Host) (bool, error) { return t.done(ctx, root) },
			Apply: func(ctx context.Context, _ kittransition.Host) error {
				if err := t.apply(context.WithValue(ctx, undoKey{}, undo), root); err != nil {
					return err
				}
				applied = append(applied, t.name)
				return nil
			},
			Undo: undo.run,
		}
		if t.paths != nil {
			register[i].Paths, register[i].MetadataPaths = t.paths(ctx, root)
		}
	}
	err := kittransition.Run(ctx, register, kittransition.Options{Root: root, Log: transitionLog,
		Backups: transitionBackups, Version: version, Report: report})
	return applied, err
}

// runTransition runs the one step of list named name the way runTransitions runs a list.
func runTransition(ctx context.Context, root string, list []transition, name string, report io.Writer) ([]string, error) {
	i := slices.IndexFunc(list, func(t transition) bool { return t.name == name })
	if i < 0 {
		return nil, fmt.Errorf("no transition %s", name)
	}
	return runTransitions(ctx, root, list[i:i+1], report)
}

// transitionFailure describes a failed run of the transitions for command and reports whether the host is as before
// the run: the run was taken back, or it failed before the first step began and changed nothing.
func transitionFailure(command string, err error) (*cli.Failure, bool) {
	var run *kittransition.RunError
	reverted := !errors.Is(err, kittransition.ErrBackupsKept) && (!errors.As(err, &run) || run.RolledBack)
	return &cli.Failure{Code: output.CodeRuntime, Message: command + ": " + err.Error(), Cause: err,
		NextStep: "Run 'sudo qhost doctor' for the cause and the next step."}, reverted
}

type reportKey struct{}

// reportOf is the report of the runTransitions that runs the step; nothing outside it.
func reportOf(ctx context.Context) io.Writer {
	if w, ok := ctx.Value(reportKey{}).(io.Writer); ok {
		return w
	}
	return io.Discard
}

type undoKey struct{}

// undoList holds what takes back the changes of one step outside its paths, in the order they were made.
type undoList struct {
	fns []func(ctx context.Context) error
}

// onUndo registers fn to take back a change the running apply made, if its run is taken back.
func onUndo(ctx context.Context, fn func(ctx context.Context) error) {
	if l, ok := ctx.Value(undoKey{}).(*undoList); ok {
		l.fns = append(l.fns, fn)
	}
}

// run takes back the changes in reverse order. It does all it can and returns every failure.
func (l *undoList) run(ctx context.Context, _ kittransition.Host) error {
	var errs []error
	for i := len(l.fns) - 1; i >= 0; i-- {
		errs = append(errs, l.fns[i](ctx))
	}
	return errors.Join(errs...)
}

// migrateProxySocketHelp is what the help of migrate says about the folder of the socket for the proxy.
const migrateProxySocketHelp = "The same holds for the folder /run/qhost-traefik of the socket for the proxy and its\n" +
	"rule /etc/tmpfiles.d/qhost-traefik.conf, where the deploy service of the system engine is set up. "

// migrateStationRunnerHelp is what the help of migrate says about the station runner.
var migrateStationRunnerHelp = "It does the same for the units of the station runner, qhost-station-runner.socket\n" +
	"and " + ownunits.Template(ownunits.StationRunner) + ", and of the one with network for updates, recipes and profiles,\n" +
	"qhost-station-runner-net.socket and " + ownunits.Template(ownunits.StationRunnerNet) + ". They run the orders that\n" +
	"'qhost control permission' allows; that permits nothing by itself. "

// migrateReactionHelp is what the help of migrate says about the reaction to a suspicion of a break-in.
var migrateReactionHelp = "The same holds for the units of the reaction to a suspicion of a break-in,\n" +
	"qhost-break-in-reaction.socket and " + ownunits.Template(ownunits.BreakInReaction) + ", which stay without effect\n" +
	"until 'qhost host security reaction on'. "

// migrateProgramCheckHelp is what the help of migrate says about the daily checks of the files.
const migrateProgramCheckHelp = "It then does the same for the service and the timer of the daily comparison of the installed\n" +
	"programs with their packages, qhost-program-check, and of the daily look for changed system files, qhost-file-check,\n" +
	"whose times follow the schedule. "

func newMigrateCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:    migrateCommand + " [previous-version]",
		Short:  "Run the transitions of this release for a host that ran an earlier one",
		Hidden: true,
		Long: "migrate is run by the self-update in the newly installed program after the files are replaced and before\n" +
			"the services restart, because only that program knows the transitions of its release; the update passes the\n" +
			"version that was installed before as the optional argument previous-version, and a run without it, such as a\n" +
			"manual one, does the same. Updates from v0.7.0 on call this command. Needs root.\n" +
			"It runs every transition that the log /var/lib/qhost-host/transitions/log.json does not name yet, in order,\n" +
			"and reports each on standard error. A transition the host already has is recorded without a backup. Before\n" +
			"any other transition runs, the files it changes are backed up below /var/lib/qhost-host/transitions/backups,\n" +
			"large trees only with owners and permissions. If a transition fails, every transition of the run is taken\n" +
			"back, with the service states it changed, and the command ends with exit code 79, so that the update puts\n" +
			"the previous program and its files back; 'sudo qhost doctor' names the cause and the next step. An update of\n" +
			"a release before that step keeps this program instead, so the run also leaves a mark beside the log, and the\n" +
			"start step of the deploy service of this version refuses until a later run of this command goes forward. If a\n" +
			"part cannot be taken back, the command names what is left and ends with another non-zero code. A repeated run\n" +
			"changes nothing more, and a release without transitions changes nothing.\n" +
			"Where the move of the deploy service to root is made and its old user and group qhost-deploy still exist, it\n" +
			"then reloads systemd, restarts the deploy service if it runs and removes them only if the service is active\n" +
			"afterwards. It then makes the drop folders for events below /var/spool/qhost-events and their tmpfiles rule for the\n" +
			"services that are set up, which the update does before they restart; a failure there is a warning. " + migrateProxySocketHelp + "It then writes the units of the root helper, qhost-helper.socket and qhost-helper@.service, where\n" +
			"they are missing or differ, reloads systemd and enables and starts the socket, restarting it when a unit changed; a\n" +
			"failure there is a warning too. " + migrateStationRunnerHelp + migrateReactionHelp + migrateProgramCheckHelp + "On the RHEL family, where sudo does not search /usr/local/bin, it then makes the link\n" +
			"/usr/bin/qhost to /usr/local/bin/qhost if nothing is there; something else there stays and is a warning. Where SELinux is active (enforcing or permissive), it then installs the policy\n" +
			"module qhost where it is missing or differs (semodule --install), which lets the deploy services start the docker\n" +
			"client under NoNewPrivileges, and sets the permanent rule\n" +
			"of the SELinux label that sshd needs for the keys of the control stations in /var/lib/qhost-control/.ssh\n" +
			"and /var/lib/qhost-control-propose/.ssh (semanage fcontext, type ssh_home_t) and relabels these folders\n" +
			"with restorecon where their labels differ; it names the commands it ran, leaves the mode of SELinux as it is, and a failure there is a warning.\n" +
			"It then renews the installed manpages that differ from those of the program, all pages, not only\n" +
			"the main one that an older self-update replaces; a failure there is a warning. It ends with 'qhost doctor'\n" +
			"read-only, without the checks of the version and of the running services, which still see the old state\n" +
			"before the restart; a finding of the severity error is a warning with the next step, and the doctor repairs\n" +
			"nothing and never fails the step.\n" +
			"The transition control-station-account sets up the system user and group qhost-control for control stations of the\n" +
			"role read: its home /var/lib/qhost-control with an empty key file, its login shell /usr/local/bin/qhost-control-shell, which\n" +
			"runs only the forced command of a station, and the rule and directory /run/qhost-control of the channel that the\n" +
			"host service opens at its next start. An account or group of that name that differs stops the step. The transition\n" +
			"control-propose-account sets up qhost-control-propose for the role propose the same way, with its own home\n" +
			"/var/lib/qhost-control-propose, key file, rule and directory /run/qhost-control-propose.\n" +
			"The transition station-stack-channels then gives every deploy service that is set up its channels for the control\n" +
			"stations: the rule /etc/tmpfiles.d/qhost-stations.conf with the folders below /run/qhost-stations, and the units\n" +
			"where they differ from those of this program; the services open the channels at the restart that follows.\n" +
			"The deploy service runs its own transitions in the start step of its unit with the same log, so a transition\n" +
			"runs once, in whichever comes first. Securing the .git of stack folders that an earlier release shared with\n" +
			"its service account runs only in that start step, after the service of the earlier release has stopped (see\n" +
			"'qhost deploy-service prepare').",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, _ []string) error {
			if selfUpdate.euid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "running the transitions needs root; run with sudo",
					NextStep: "Run the same command with sudo."}
			}
			_, err := runMigrate(c, program)
			return err
		},
	}
}

// runMigrate runs the transitions for 'update migrate' and maps the result to its exit code, then removes the old
// account of the deploy service and renews the manpages. It returns the names of the transitions it applied.
func runMigrate(c *cobra.Command, program *cobracli.Program) ([]string, error) {
	ctx, root, stderr := c.Context(), selfUpdate.root, c.ErrOrStderr()
	applied, err := runTransitions(ctx, root, transitions, stderr)
	if err != nil {
		f, reverted := transitionFailure("update "+migrateCommand, err)
		if reverted {
			if err := markTakenBack(root); err != nil {
				f.Message += "; the mark that keeps the deploy service from starting is missing: " + err.Error()
			}
			return nil, &cobracli.Exit{Code: selfupdate.ExitTransitionReverted, Err: f}
		}
		f.NextStep = "Run 'sudo qhost doctor' for the cause and the next step, then run 'sudo qhost update " +
			migrateCommand + "' again."
		return nil, f
	}
	// Before the restart below, whose start step would refuse.
	if err := clearTakenBack(root); err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Cause: err,
			Message:  "update " + migrateCommand + ": the transitions are made, but the deploy service would still refuse to start: " + err.Error(),
			NextStep: "Fix the cause named in the message, then run 'sudo qhost update " + migrateCommand + "' again."}
	}
	// Before the restart of the account removal, so the service starts with its drop folder in place.
	reportEvents(ctx, root, stderr)
	reportProxySocket(ctx, root, stderr)
	if err := deployHost(root).RemoveOldAccount(ctx, stderr); err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Cause: err,
			Message: "update " + migrateCommand + ": the transitions are made, but the old account of the deploy service stays: " +
				err.Error(),
			NextStep: "Fix the cause named in the message, then run 'sudo qhost update " + migrateCommand + "' again."}
	}
	reportHelper(ctx, root, stderr)
	reportStationRunner(ctx, root, stderr)
	reportBreakInReaction(ctx, root, stderr)
	reportProgramCheck(ctx, root, stderr)
	reportFileCheck(ctx, root, stderr)
	reportSudoLink(root, stderr)
	reportSELinux(ctx, root, stderr)
	reportManpages(program, root, stderr)
	warnAfterUpdate(c.Context(), stderr, doctorSkipRunning...)
	return applied, output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
		{Name: "transitions", Value: len(transitions)},
		{Name: "applied", Value: strings.Join(applied, ", ")},
	}})
}
