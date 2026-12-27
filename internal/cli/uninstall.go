package cli

import (
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/uninstall"
)

// uninstallEnv is everything the removal takes from the host. Production code never changes it; tests replace
// it so that no real path, systemctl or user database is involved.
type uninstallEnv struct {
	host uninstall.Host
	euid func() int
}

var uninstaller = uninstallEnv{euid: os.Geteuid}

// manpageNames returns the file names of the manpages that 'manpage' writes for the command tree below root:
// one page for each available command and the page of the program itself.
func manpageNames(root *cobra.Command) []string {
	// The completion command exists only once the command line runs; its pages are written like the others.
	root.InitDefaultCompletionCmd()
	var out []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if sub.IsAvailableCommand() && !sub.IsAdditionalHelpTopicCommand() {
				walk(sub)
			}
		}
		out = append(out, strings.ReplaceAll(c.CommandPath(), " ", "-")+".1")
	}
	walk(root)
	return out
}

// uninstallSocketsHelp is what the help of uninstall says about the socket units and the permissions of the stations.
var uninstallSocketsHelp = "The sockets of the station runners, of the reaction to a suspicion of a break-in and of the root helper are stopped and disabled first, and their units\n" +
	"qhost-station-runner.socket, " + ownunits.Template(ownunits.StationRunner) + ",\n" +
	"qhost-station-runner-net.socket, " + ownunits.Template(ownunits.StationRunnerNet) + ",\n" +
	"qhost-break-in-reaction.socket, " + ownunits.Template(ownunits.BreakInReaction) + ", qhost-helper.socket and qhost-helper@.service\n" +
	"are deleted with the others. What the control stations may run without an approval,\n" +
	"/etc/qhost/station-permissions.json, and the setting of the automatic reaction, /etc/qhost/break-in-reaction.json,\n" +
	"are deleted too, also without --purge.\n"

func newUninstallCommand(program *cobracli.Program) *cobra.Command {
	var purge bool
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove qhost and the deploy service from this host",
		Long: "uninstall stops and disables the host service qhost and, if it is set up, the deploy service qhost-deploy, and\n" +
			"deletes the program, both units, the drop-in of the deploy unit, the drop-in of the machine key of the vault, /etc/tmpfiles.d/qhost-deploy.conf with its\n" +
			"channel directory, the manpages and, on the RHEL family, the link /usr/bin/qhost if it leads to the program. The state of both services, the configuration of the deploy services, the\n" +
			"journal of the host changes and the machine key of the vault, the system user qhost and the group qhost stay.\n" +
			"Where SELinux is active, the policy module qhost and the rule of /run/qhost-traefik are removed too.\n" +
			"With --purge it also deletes /var/lib/qhost, /var/lib/qhost-deploy (credentials and backups included),\n" +
			"/etc/qhost-deploy (the host window), /etc/qhost/areas.json (the purpose areas), /var/lib/qhost-host (the journal and the machine key of the vault) and the users and groups; that cannot\n" +
			"be undone.\n" +
			"The stack folders, their data and the containers are never touched, and containers keep running. If a\n" +
			"deletion would reach a bound stack folder, nothing is changed.\n" +
			"Uninstalling needs root. It first shows what it will do and the exact commands, then asks once; scripts\n" +
			"and agents give --confirm and --yes instead. Without both, where nobody can answer, it changes nothing (exit\n" +
			"code 2). The system instance's drop folder /var/spool/qhost-events/system and the rule\n" +
			"/etc/tmpfiles.d/qhost-events.conf are deleted, and so are /etc/tmpfiles.d/qhost-stations.conf and /run/qhost-stations; the spool folder /var/spool/qhost-events goes with --purge only. A removal that stopped at a step continues from there when run again.\n" +
			"Every deploy service instance for a rootless engine that is set up (see 'qhost help deploy-setup') is stopped and\n" +
			"disabled with systemctl disable --now, and its /etc/tmpfiles.d/qhost-deploy-<user>.conf, channel directory\n" +
			"/run/qhost-deploy-<user>, drop folder /var/spool/qhost-events/<user> and drop-in directory (only if empty) are deleted, and last the template unit\n" +
			"qhost-deploy@.service; with --purge also /var/lib/qhost-deploy-<user> and /etc/qhost-deploy-<user>. The users,\n" +
			"their homes, their rootless engines and containers always stay.\n" +
			uninstallSocketsHelp +
			"Each open order that would take a change of the journal back after its deadline has its timer qhost-revert-<id>.timer stopped, and that\n" +
			"timer, its service, its link in timers.target.wants and its stamp in /var/lib/systemd/timers are deleted; these changes then stay.\n" +
			"Where the webhook receiver is set up, it is stopped and disabled too, and its unit, /etc/tmpfiles.d/qhost-hook.conf and\n" +
			"/run/qhost-hook are deleted; with --purge also /etc/qhost-hook and the user and group qhost-hook.\n" + uninstallFirewallHelp + uninstallUserHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if uninstaller.euid() != 0 {
				return &cli.Failure{Code: output.CodePermission, Message: "uninstalling qhost needs root; run with sudo",
					NextStep: "Run the same command with sudo."}
			}
			var plan uninstall.Plan
			look := func() (_ string, err error) {
				if plan, err = uninstaller.host.Plan(purge, manpageNames(c.Root()), service.BoundDirs(stateDir())); err != nil {
					return "", uninstallFailure(err, false)
				}
				if plan.Empty() {
					return "", errNothingToDo
				}
				return uninstallText(plan), nil
			}
			question := func() string { return "Remove qhost with these steps?" }
			return changeBySteps(c, clitext.ConsentOf(program, gate), question, look, func() error {
				if err := plan.Apply(c.Context()); err != nil {
					return uninstallFailure(err, true)
				}
				return emitUninstall(c, program, purge, len(plan.Steps))
			}, func() error { return emitUninstall(c, program, purge, 0) })
		},
	}
	cmd.Flags().BoolVar(&purge, "purge", false, "also delete the state of both services, the journal of the host changes, the configuration of the webhook receiver, the system users and the group qhost")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true, Change: true})
	return cmd
}

func uninstallFailure(err error, started bool) *cli.Failure {
	next := "Fix the cause named in the message; nothing was changed. Then run the command again."
	if started {
		next = "Fix the cause named in the message, then run the command again; steps already done are not repeated."
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "uninstall: " + err.Error(), NextStep: next, Cause: err}
}

// uninstallText is the question: the sentence and, below it, the exact commands.
func uninstallText(p uninstall.Plan) string {
	var b strings.Builder
	b.WriteString(p.Sentence())
	b.WriteString("\nThese steps run as root:\n")
	for _, c := range p.Commands() {
		b.WriteString("  " + c + "\n")
	}
	return b.String()
}

func emitUninstall(c *cobra.Command, program *cobracli.Program, purge bool, steps int) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
		{Name: "uninstalled", Value: true},
		{Name: "purged", Value: purge},
		{Name: "changed", Value: steps > 0},
		{Name: "steps", Value: steps},
	}})
}

// uninstallUserHelp describes the command of a user installation, which the manpage of a release does not show.
const uninstallUserHelp = "\n\nA qhost installed for one user with install-user.sh ('qhost help qhost') is removed with 'qhost uninstall --confirm'\n" +
	"without root: the program, its manpages and documents and the PATH line of the installer. The vault of your own\n" +
	"control station stays unless --delete-vault is given, which asks once more and cannot be undone."

// uninstallFirewallHelp is the part of the help on the firewall for containers.
const uninstallFirewallHelp = "Where the firewall for containers is on (see 'qhost help host-admin'), its block goes from /etc/ufw/after.rules and\n" +
	"/etc/ufw/after6.rules, ufw is reloaded and the chain DOCKER-USER is emptied; under firewalld the unit\n" +
	"qhost-firewall-containers.service is stopped and disabled, the nftables table inet qhost is removed, and the unit and\n" +
	"/etc/qhost/firewall-containers.nft are deleted. The ports opened in the firewall stay open.\n" +
	"The list of open ports in /etc/qhost-deploy/firewall-ports.json then says that the firewall for containers is off."
