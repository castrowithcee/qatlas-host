package controlcli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

const (
	restartAction = "service.restart"
	upgradeAction = "packages.upgrade"
	installAction = "recipe.install"

	runDirect   = "direct"
	runProposal = "proposal"
)

// directHelp is the part of the long help of a command that runs directly where the coupled host permits it.
const directHelp = "First it asks that host what it permits this station ('qhost control allowed') and says whether the change runs\n" +
	"directly or becomes a proposal. It runs directly only where an administrator of that host permits it with\n" +
	"'sudo qhost control permission add', with --confirm, on this host as root (with sudo, except for your own control\n" +
	"station) and never with --agent; without --confirm nothing is sent then. The host decides again about the order, and\n" +
	"where it needs an approval after all, a proposal is made and the output says so. Where 'proposal' is announced, nothing\n" +
	"runs directly. --as-proposal always sends a proposal.\n\n"

const (
	restartLong = "restart-service restarts one service on a coupled host, named by its full unit name such as nginx.service. It does not\n" +
		"restart the host.\n\n" + directHelp +
		"A direct order is sent once and followed for up to 2 minutes; 'qhost control order <number>' asks later. An order whose\n" +
		"answer is lost is never sent again by itself. " + proposeHelp
	updatesLong = "updates installs all updates that are available on a coupled host when the change runs there. It never restarts the host;\n" +
		"the output says when a restart is needed.\n\n" + directHelp + longRunHelp + proposeHelp
	recipeLong = "recipe installs the software recipe <name> on a coupled host with its default settings. 'qhost software list'\n" +
		"shows the recipes this host knows; a recipe that needs settings or a secret is refused here, because an administrator\n" +
		"gives them on that host. A name this host does not know is sent as a proposal, since the version of qhost there may know it.\n\n" + directHelp +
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
	// ports are those this version knows the change to need.
	ports []string
	order control.ControlOrderArgs
	// wait is how long the order is followed.
	wait *time.Duration
}

func restartOf(a *control.ControlProposeArgs, args []string) (directChange, error) {
	a.RestartService = args[0]
	return directChange{action: restartAction, group: control.StationGroupServices, kind: "the restart of services", title: "The restart of " + args[0],
		target: args[0], order: control.ControlOrderArgs{RestartService: args[0]}, wait: &orderWait}, nil
}

func updatesOf(a *control.ControlProposeArgs, _ []string) (directChange, error) {
	a.Updates = true
	return directChange{action: upgradeAction, group: control.StationGroupUpdates, kind: "the install of updates", title: "The install of all updates",
		order: control.ControlOrderArgs{Updates: control.OrderUpdatesAll}, wait: &longOrderWait}, nil
}

func recipeOf(a *control.ControlProposeArgs, args []string) (directChange, error) {
	if err := recipes.CheckElsewhere(args[0]); err != nil {
		return directChange{}, clitext.UsageFailure(err.Error(), "Install it on that host with 'sudo qhost software install "+args[0]+"'.")
	}
	a.Recipe = args[0]
	ch := directChange{action: installAction, group: control.StationGroupRecipes, kind: "the install of recipes", title: "The install of " + args[0],
		target: args[0], order: control.ControlOrderArgs{Recipe: args[0]}, wait: &longOrderWait}
	if recipes.CheckDirect(args, false) != nil {
		ch.always = "this recipe always needs an approval"
	}
	ch.ports, _ = recipes.Direct(args[0])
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
			_, _ = fmt.Fprintf(w, "%s on %s is sent as a proposal: %s.\n", clitext.Plain(ch.title), clitext.Plain(a.Host), why)
			if lacking {
				writeKeyHint(w, a.Host, ch.group, key)
			}
			return sendProposal(c, program, b, a, key)
		}
		_, _ = fmt.Fprintf(w, "%s on %s runs directly, without an approval there.\n", clitext.Plain(ch.title), clitext.Plain(a.Host))
		if err := b.Allow("control propose "+name, true); err != nil {
			return err
		}
		return gate.Run(cobracli.Request{Changes: true}, func() error { return sendOrder(c, program, b, a, ch, key) })
	}
	addCoupledHostFlag(&c, &a.Host)
	c.Flags().StringVar(&a.Reason, "reason", "", "why the change is proposed, at most 500 characters (optional); a direct run has none")
	c.Flags().BoolVar(&asProposal, "as-proposal", false, "send a proposal even where the host permits a direct run")
	gate = program.AddGate(&c, cobracli.Gates{Change: true})
	return &c
}
