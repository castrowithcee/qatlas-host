package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	kittransition "github.com/castrowithcee/qatlas-kit/transition"

	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
)

func newDeployPrepareCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:    "prepare",
		Short:  "Run the transitions of the deploy service before it starts",
		Hidden: true,
		Long: "prepare is the start step of the deploy service unit (ExecStartPre=+), which systemd runs as root before the\n" +
			"service opens its channel. It runs the transitions of the deploy service that the log\n" +
			"/var/lib/qhost-host/transitions/log.json does not name yet, in order, the way 'qhost update migrate' does with\n" +
			"the same log, and reports each on standard error, which is the service log: a transition the host already has\n" +
			"is recorded without a backup, any other one is backed up first. A transition changes only what belongs to it\n" +
			"and follows no links. The move of an older setup to root keeps the user and group qhost-deploy; the step after\n" +
			"the start, 'qhost deploy-service started', removes them once the service runs as root. Where 'sudo qhost update\n" +
			"migrate' of this version took its run back and left its mark, the step refuses before any transition, the\n" +
			"service does not start, and only a later run of that command that goes forward lets it start again. In the\n" +
			"stack folders the step touches\n" +
			"only two things. The first: where /etc/qhost-deploy belongs to the user or group number of qhost-deploy, or to\n" +
			"one that no account has any more, it gives that number back to root, in /etc/qhost-deploy (root:root, mode\n" +
			"0755) and in the bound folders of the system engine outside their data folders, owner and group each on their\n" +
			"own, modes unchanged; a folder whose data folders cannot be told is reported and left, and the transition\n" +
			"fails. The second: the .git of a bound folder of the system engine that an earlier release shared with the\n" +
			"group of its service account (core.sharedRepository=group): it makes it root-only as 'qhost source secure'\n" +
			"does and reports each folder. A folder whose .git differs from that setup in anything else, or cannot be\n" +
			"secured, is reported with the next step, keeps the finding git-unsafe and never stops the start; a later start\n" +
			"does not try it again. The step neither reloads systemd nor restarts the unit. If a transition fails, every\n" +
			"transition of the run is taken back, the command fails and the service does not start; 'sudo qhost doctor'\n" +
			"names the cause and the next step, and a new start runs the transitions again. If a part cannot be taken back,\n" +
			"the message names what is left. Afterwards it removes the socket and the lock of the service channel that an\n" +
			"earlier release left to another user, where no process holds the lock, because the service refuses a lock it\n" +
			"does not own. Then it makes the drop folders for events in /var/spool/qhost-events and their tmpfiles rule\n" +
			"/etc/tmpfiles.d/qhost-events.conf where they are missing or differ (a failure is a warning). Then it renews the installed manpages that differ from those of this program, because the\n" +
			"self-update of an older release replaces only the main page and the host service runs without root; a\n" +
			"failure there is a warning on standard error and does not stop the start. Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if deploySetup.euid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "preparing the deploy service needs root; run with sudo",
					NextStep: "Start the service through its unit: sudo systemctl start qhost-deploy"}
			}
			if isTakenBack(deploySetup.host.Root) {
				return &cli.Failure{Code: output.CodeRuntime,
					Message: "deploy-service prepare: the update to " + version + " took its transitions back, so the deploy service does not start",
					NextStep: "Run 'sudo qhost doctor' for the cause and the next step, then 'sudo qhost update " + migrateCommand +
						"', then start the service: sudo systemctl start qhost-deploy"}
			}
			_, err := runTransitions(c.Context(), deploySetup.host.Root, deployServiceTransitions, c.ErrOrStderr())
			switch {
			case errors.Is(err, kittransition.ErrBackupsKept):
				// The transitions are made; a later run removes the backups.
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %v\n", err)
			case err != nil:
				f, _ := transitionFailure("deploy-service prepare", err)
				f.Message += "; the deploy service does not start"
				f.NextStep = "Run 'sudo qhost doctor' for the cause and the next step; a new start of the service runs the transitions again."
				return f
			}
			finishPrepare(c, program)
			return nil
		},
	}
}

// removeStaleChannel runs at every start, not as a transition: the old service leaves its socket and lock whenever
// it ends without cleaning up. A failure is a warning, since the service then names the file it refuses.
// finishPrepare does what follows the transitions and never stops the start: the stale channel files, the drop
// folders for events and the manpages.
func finishPrepare(c *cobra.Command, program *cobracli.Program) {
	removeStaleChannel(c.ErrOrStderr())
	reportEvents(c.Context(), deploySetup.host.Root, c.ErrOrStderr())
	reportProxySocket(c.Context(), deploySetup.host.Root, c.ErrOrStderr())
	reportManpages(program, deploySetup.host.Root, c.ErrOrStderr())
}

// reportEvents makes the drop folders for events and warns when that fails: without its folder the service runs, and
// an event it cannot drop is reported where it happens.
func reportEvents(ctx context.Context, root string, w io.Writer) {
	if err := deployHost(root).RefreshEvents(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: make the drop folders for events: %v\n", err)
	}
}

// reportProxySocket makes the folder of the socket for the proxy and warns when that fails: without it the
// service runs and only routes from labels are missing.
func reportProxySocket(ctx context.Context, root string, w io.Writer) {
	if err := deployHost(root).RefreshProxySocket(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: make the folder of the socket for the proxy: %v\n", err)
	}
}

// reportHelper brings the units of the root helper to this program and warns when that fails: the helper is
// not needed for the services to run, and the doctor names what is missing.
func reportHelper(ctx context.Context, root string, w io.Writer) {
	if err := deployHost(root).RefreshHelper(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: set up the root helper: %v\n", err)
	}
}

// reportStationRunner is reportHelper for the units of the station runner: without them every order of a control station
// needs an approval.
func reportStationRunner(ctx context.Context, root string, w io.Writer) {
	if err := deployHost(root).RefreshStationRunner(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: set up the station runner: %v\n", err)
	}
}

// reportBreakInReaction is reportHelper for the units of the reaction to a suspicion of a break-in.
func reportBreakInReaction(ctx context.Context, root string, w io.Writer) {
	if err := deployHost(root).RefreshBreakInReaction(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: set up the reaction to a suspicion of a break-in: %v\n", err)
	}
}

// reportProgramCheck is reportHelper for the units of the daily comparison of the installed programs with their packages.
func reportProgramCheck(ctx context.Context, root string, w io.Writer) {
	if err := deployHost(root).RefreshProgramCheck(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: set up the comparison of the installed programs with their packages: %v\n", err)
	}
}

// reportFileCheck is reportHelper for the units of the daily look for changed system files.
func reportFileCheck(ctx context.Context, root string, w io.Writer) {
	if err := deployHost(root).RefreshFileCheck(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: set up the look for changed system files: %v\n", err)
	}
}

// reportSudoLink makes the link that lets sudo find the program on the RHEL family. A failure is a warning: the
// doctor names it.
func reportSudoLink(root string, w io.Writer) {
	if !sudolink.Wanted(root) {
		return
	}
	state, err := sudolink.Ensure(root)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(w, "warning: make the link %s: %v\n", sudolink.Path, err)
	case state == sudolink.Foreign:
		_, _ = fmt.Fprintf(w, "warning: %s is not from qhost and stays; 'sudo qhost' may not find this program\n", sudolink.Path)
	}
}

func removeStaleChannel(w io.Writer) {
	if err := deployHost(deploySetup.host.Root).RemoveStaleChannel(); err != nil {
		_, _ = fmt.Fprintf(w, "warning: remove the channel files of an earlier release: %v\n", err)
	}
}
