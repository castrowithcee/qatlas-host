package controlcli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

const (
	restartAction   = "service.restart"
	upgradeAction   = "packages.upgrade"
	securityAction  = "packages.upgrade-security"
	refreshAction   = "packages.refresh"
	installAction   = "recipe.install"
	configureAction = "recipe.configure"

	runDirect   = "direct"
	runProposal = "proposal"
)

// directHelp is the part of the long help of a command that runs directly where the coupled host permits it.
const directHelp = "First it asks that host what it permits this station ('qhost control allowed') and says whether the change runs\n" +
	"directly or becomes a proposal. It runs directly only where an administrator of that host permits it with\n" +
	"'sudo qhost control permission add', after a yes at the terminal or with --confirm, on this host as root (with sudo, except for your own control\n" +
	"station) and never with --agent; where nobody can answer, nothing is sent without it. The host decides again about the order, and\n" +
	"where it needs an approval after all, a proposal is made and the output says so. Where 'proposal' is announced, nothing\n" +
	"runs directly. --as-proposal always sends a proposal.\n\n"

const (
	restartLong = "restart-service restarts one service on a coupled host, named by its full unit name such as nginx.service. It does not\n" +
		"restart the host.\n\n" + directHelp +
		"A direct order is sent once and followed for up to 2 minutes; 'qhost control order <number>' asks later. An order whose\n" +
		"answer is lost is never sent again by itself. " + proposeHelp
	updatesLong = "updates installs all updates that are available on a coupled host when the change runs there. --security installs only the\n" +
		"security updates and --refresh only loads the list of packages. It never restarts the host; the output says when a restart\n" +
		"is needed. Security updates alone run only directly: that host takes a proposal for them only with the names of the\n" +
		"packages, which this station does not know, so without a direct run nothing is sent.\n\n" + directHelp + longRunHelp + proposeHelp
	recipeLong = "recipe installs the software recipe <name> on a coupled host, or with --configure sets up the one that is installed there.\n" +
		"Settings are given as key=value, as with 'qhost software install'; 'qhost software show <name>' lists them. A setting that\n" +
		"is not named takes its default, also with --configure, and only a configure that names all of them runs directly. A secret\n" +
		"setting, an option and a recipe that needs or makes a secret for its install are refused here, because an administrator\n" +
		"gives them on that host. A name this host does not know is sent as a proposal without settings, since the version of qhost\n" +
		"there may know it.\n\n" + directHelp +
		"A recipe that changes who reaches the host, its firewall, a VPN or who is banned is always a proposal, and so is Docker.\n" +
		"A direct order never opens a port: the command names the ports the software needs, and an administrator there opens them.\n" +
		"It never replaces a file that was changed by hand on that host.\n\n" + longRunHelp + proposeHelp
	longRunHelp = "A direct order is sent once and followed for up to 15 minutes; 'qhost control order <number>' asks later, since installing\n" +
		"packages may take longer. An order whose answer is lost is never sent again by itself. "
)

// directChange is one change of a coupled host that can run without an approval.
type directChange struct {
	// action is the action of the host, group the one that permits it and kind what the group permits.
	action, group, kind string
	// title begins a sentence and target is what the action runs on, empty for the host.
	title, target string
	// always is why the change needs an approval whatever the host permits, empty for none.
	always string
	// noProposal is why the change cannot be proposed, empty when it can.
	noProposal string
	// ports are those this version knows the change to need.
	ports []string
	// settings are those of a recipe, shown behind the target.
	settings []string
	order    control.ControlOrderArgs
	// wait is how long the order is followed.
	wait *time.Duration
}

func restartOf(a *control.ControlProposeArgs, args []string) (directChange, error) {
	a.RestartService = args[0]
	return directChange{action: restartAction, group: control.StationGroupServices, kind: "the restart of services", title: "The restart of " + args[0],
		target: args[0], order: control.ControlOrderArgs{RestartService: args[0]}, wait: &orderWait}, nil
}

func proposeUpdatesCommand(program *cobracli.Program, env Env) *cobra.Command {
	var security, refresh bool
	c := directCommand(program, env, cobra.Command{Use: "updates", Args: cobra.NoArgs,
		Short: "Install updates on a coupled host, directly where it permits that, else as a proposal", Long: updatesLong},
		func(a *control.ControlProposeArgs, _ []string) (directChange, error) {
			return updatesOf(a, security, refresh)
		})
	c.Flags().BoolVar(&security, "security", false, "install the security updates only; this runs directly or not at all")
	c.Flags().BoolVar(&refresh, "refresh", false, "only load the list of packages; nothing is installed")
	c.MarkFlagsMutuallyExclusive("security", "refresh")
	return c
}

func updatesOf(a *control.ControlProposeArgs, security, refresh bool) (directChange, error) {
	ch := directChange{group: control.StationGroupUpdates, kind: "the install of updates", wait: &longOrderWait}
	switch {
	case security:
		ch.action, ch.title, ch.order.Updates = securityAction, "The install of the security updates", control.OrderUpdatesSecurity
		ch.noProposal = "that host takes a proposal for security updates only with the names of the packages, which this station does not know"
	case refresh:
		a.Refresh = true
		ch.action, ch.title, ch.order.Updates = refreshAction, "The refresh of the package list", control.OrderUpdatesRefresh
		ch.kind = "the refresh of the package list"
	default:
		a.Updates = true
		ch.action, ch.title, ch.order.Updates = upgradeAction, "The install of all updates", control.OrderUpdatesAll
	}
	return ch, nil
}

func proposeRecipeCommand(program *cobracli.Program, env Env) *cobra.Command {
	var configure bool
	c := directCommand(program, env, cobra.Command{Use: "recipe <name> [key=value...]", Args: cobra.MinimumNArgs(1),
		Short: "Install or set up a software recipe on a coupled host, directly where it permits that, else as a proposal", Long: recipeLong},
		func(a *control.ControlProposeArgs, args []string) (directChange, error) {
			return recipeOf(a, args, configure)
		})
	c.Flags().BoolVar(&configure, "configure", false, "set up the recipe that is installed there with these settings")
	return c
}

func recipeOf(a *control.ControlProposeArgs, args []string, configure bool) (directChange, error) {
	name, settings := args[0], args[1:]
	verb, action, title, kind := "install", installAction, "The install of ", "the install of recipes"
	if configure {
		verb, action, title, kind = "configure", configureAction, "The settings of ", "the settings of recipes"
	}
	if err := recipes.CheckElsewhereSettings(name, settings, configure); err != nil {
		return directChange{}, clitext.UsageFailure(clitext.Plain(err.Error()),
			"Do it on that host with 'sudo qhost software "+verb+" "+clitext.Plain(name)+"'.")
	}
	a.Recipe, a.Settings, a.Configure = name, settings, configure
	ch := directChange{action: action, group: control.StationGroupRecipes, kind: kind, title: title + name, target: name, settings: settings,
		order: control.ControlOrderArgs{Recipe: name, Settings: settings, Configure: configure}, wait: &longOrderWait}
	ch.ports, _ = recipes.Direct(name)
	if err := recipes.CheckDirect(args, configure); err != nil {
		ch.always = "this recipe always needs an approval"
		if _, listed := recipes.Direct(name); listed {
			ch.always = err.Error()
		}
	}
	return ch, nil
}

// directCommand completes c, whose change set fills in from the arguments of the command line. It runs the change where
// the coupled host permits it and sends a proposal everywhere else, and says before which of the two it is.
func directCommand(program *cobracli.Program, env Env, c cobra.Command, set func(*control.ControlProposeArgs, []string) (directChange, error)) *cobra.Command {
	var a control.ControlProposeArgs
	var asProposal bool
	var gate *cobracli.Gate
	name := strings.Fields(c.Use)[0]
	c.RunE = func(c *cobra.Command, args []string) error {
		var ch directChange
		b, err := env.openCoupled(c, "propose", a.Host, func() (err error) { ch, err = set(&a, args); return err })
		if err != nil {
			return err
		}
		defer b.Close()
		key, err := stationKey(c, b, a.Host)
		if err != nil {
			return err
		}
		why, lacking := ch.always, false
		if why == "" {
			if why, err = announceDirect(c, b, a.Host, ch); err != nil {
				return err
			}
			lacking = why != ""
		}
		switch {
		case why != "":
		case env.agent != nil && env.agent():
			why = "an agent never runs an action directly"
		case asProposal:
			why = "--as-proposal asks for one"
		}
		w := c.ErrOrStderr()
		if len(ch.ports) > 0 {
			_, _ = fmt.Fprintf(w, "%s needs %s open on %s. This change opens no port.\n", clitext.Plain(ch.target), strings.Join(ch.ports, ", "), clitext.Plain(a.Host))
		}
		if why != "" {
			return fallBack(c, program, b, a, ch, why, lacking, key)
		}
		_, _ = fmt.Fprintf(w, "%s on %s runs directly, without an approval there.\n", clitext.Plain(ch.title), clitext.Plain(a.Host))
		if err := b.Allow("control propose "+name, true); err != nil {
			return err
		}
		look := func() (now, why string, err error) {
			if now, err = stationKey(c, b, a.Host); err == nil {
				_, why, err = directPermission(c, b, a.Host, ch)
			}
			return now, why, err
		}
		question := "Run this on " + clitext.Plain(a.Host) + " now: " + strings.ToLower(ch.title[:1]) + clitext.Plain(ch.title[1:]) + "?"
		return sendAsked(c, clitext.ConsentOf(program, gate), question, key, look, func() error { return sendOrder(c, program, b, a, ch, key) })
	}
	addCoupledHostFlag(&c, &a.Host)
	c.Flags().StringVar(&a.Reason, "reason", "", "why the change is proposed, at most 500 characters (optional); a direct run has none")
	c.Flags().BoolVar(&asProposal, "as-proposal", false, "send a proposal even where the host permits a direct run")
	gate = program.AddGate(&c, cobracli.Gates{Change: true})
	return &c
}

// fallBack sends the proposal of a change that does not run directly, for the reason why, or fails where it has none.
// With lacking the permission is missing, so it says how to give it.
func fallBack(c *cobra.Command, program *cobracli.Program, b Backend, a control.ControlProposeArgs, ch directChange, why string, lacking bool, key string) error {
	w := c.ErrOrStderr()
	if ch.noProposal == "" {
		_, _ = fmt.Fprintf(w, "%s on %s is sent as a proposal: %s.\n", clitext.Plain(ch.title), clitext.Plain(a.Host), why)
	}
	if lacking {
		writeKeyHint(w, a.Host, ch.group, key)
	}
	if ch.noProposal != "" {
		return noProposal(a.Host, ch, why)
	}
	return sendProposal(c, program, b, a, key)
}

// noProposal is the failure of a change that cannot run directly, for the reason why, and has no proposal.
func noProposal(host string, ch directChange, why string) error {
	return &cli.Failure{Code: output.CodeInvalidRequest,
		Message:  fmt.Sprintf("%s on %s does not run directly (%s) and cannot be proposed: %s; nothing was sent", ch.title, clitext.Plain(host), why, ch.noProposal),
		NextStep: "Propose all updates with 'qhost control propose updates --host " + clitext.Plain(host) + "', or an administrator there installs the security updates."}
}
