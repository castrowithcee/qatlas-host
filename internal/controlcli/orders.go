package controlcli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// How a sent order is followed; tests shorten both.
var (
	orderPoll = 2 * time.Second
	orderWait = 2 * time.Minute
)

const restartAction = "service.restart"

const (
	runDirect   = "direct"
	runProposal = "proposal"
)

const restartLong = "restart-service restarts one service on a coupled host, named by its full unit name such as nginx.service. It does not\n" +
	"restart the host.\n\n" +
	"First it asks that host what it permits this station ('qhost control allowed') and says whether the restart runs\n" +
	"directly or becomes a proposal. It runs directly only where an administrator of that host permits it with\n" +
	"'sudo qhost control permission add', with --confirm, on this host as root (with sudo, except for your own control\n" +
	"station) and never with --agent; without --confirm nothing is sent then. The host decides again about the order, and\n" +
	"where it needs an approval after all, a proposal is made and the output says so. Where 'proposal' is announced, nothing\n" +
	"runs directly. --as-proposal always sends a proposal.\n\n" +
	"A direct order is sent once and followed for up to 2 minutes; 'qhost control order <number>' asks later. An order whose\n" +
	"answer is lost is never sent again by itself. " + proposeHelp

func newRestartServiceCommand(program *cobracli.Program, env Env) *cobra.Command {
	var a control.ControlProposeArgs
	var asProposal bool
	var gate *cobracli.Gate
	c := &cobra.Command{Use: "restart-service <unit>", Args: cobra.ExactArgs(1),
		Short: "Restart a service on a coupled host, directly where it permits that, else as a proposal", Long: restartLong}
	c.RunE = func(c *cobra.Command, args []string) error {
		a.RestartService = args[0]
		b, err := env.openCoupled(c, "propose", a.Host, nil)
		if err != nil {
			return err
		}
		defer b.Close()
		key, err := stationKey(c, b, a.Host)
		if err != nil {
			return err
		}
		why, err := announceDirect(c, b, a.Host)
		if err != nil {
			return err
		}
		lacking := why != ""
		switch {
		case why != "":
		case env.agent != nil && env.agent():
			why = "an agent never runs an action directly"
		case asProposal:
			why = "--as-proposal asks for one"
		}
		w := c.ErrOrStderr()
		if why != "" {
			_, _ = fmt.Fprintf(w, "The restart of %s on %s is sent as a proposal: %s.\n", clitext.Plain(a.RestartService), clitext.Plain(a.Host), why)
			if lacking {
				writeKeyHint(w, a.Host, key)
			}
			return sendRestartProposal(c, program, b, a, key)
		}
		_, _ = fmt.Fprintf(w, "The restart of %s on %s runs directly, without an approval there.\n", clitext.Plain(a.RestartService), clitext.Plain(a.Host))
		if err := b.Allow("control propose restart-service", true); err != nil {
			return err
		}
		return gate.Run(cobracli.Request{Changes: true}, func() error { return sendOrder(c, program, b, a, key) })
	}
	addCoupledHostFlag(c, &a.Host)
	c.Flags().StringVar(&a.Reason, "reason", "", "why the change is proposed, at most 500 characters (optional); a direct run has none")
	c.Flags().BoolVar(&asProposal, "as-proposal", false, "send a proposal even where the host permits a direct run")
	gate = program.AddGate(c, cobracli.Gates{Change: true})
	return c
}

// announceDirect shows what host permits this station and returns why the restart needs a proposal, empty when it may
// run directly. A host that cannot say counts as one that permits nothing; a host that cannot be asked fails.
func announceDirect(c *cobra.Command, b Backend, host string) (why string, err error) {
	var res control.StationPermissionsResult
	err = b.Run(c.Context(), control.CoupledTimeout, control.ControlPermissionsCommand, control.ControlPermissionsArgs{Host: host}, &res)
	var remote *control.Error
	if errors.As(err, &remote) {
		switch remote.Code {
		case control.CodeCoupledUnsupported, control.CodeUnknownCommand:
			return "the version of qhost there permits no direct run", nil
		case control.CodeCoupledRefused, control.CodeCoupledInvalid:
			return "that host did not say what it permits", nil
		}
	}
	if err != nil {
		return "", coupledFailure(b, err, host)
	}
	w := c.ErrOrStderr()
	writePermissions(w, host, res)
	if !slices.ContainsFunc(res.Groups, func(g control.StationPermission) bool { return slices.Contains(g.Actions, restartAction) }) {
		return "that host does not permit this station the restart of services without an approval", nil
	}
	return "", nil
}

// stationKey is the fingerprint of the key host holds of this station, empty when this host's service cannot say.
func stationKey(c *cobra.Command, b Backend, host string) (string, error) {
	var res control.ControlStationKeyResult
	err := b.Run(c.Context(), control.CoupledTimeout, control.ControlStationKeyCommand, control.ControlPermissionsArgs{Host: host}, &res)
	var remote *control.Error
	if errors.As(err, &remote) && remote.Code == control.CodeUnknownCommand {
		return "", nil
	}
	if err != nil {
		return "", coupledFailure(b, err, host)
	}
	return res.KeyFingerprint, nil
}

// writeKeyHint says how an administrator of host permits the restart of services, naming the key of this station.
func writeKeyHint(w io.Writer, host, key string) {
	if key == "" {
		return
	}
	_, _ = fmt.Fprintf(w, "To permit it, an administrator on %s runs 'sudo qhost control permission add <id> %s --key %s', where <id> is this station in 'qhost control list' there.\n",
		clitext.Plain(host), control.StationGroupServices, clitext.Plain(key))
}

func writePermissions(w io.Writer, host string, res control.StationPermissionsResult) {
	if len(res.Groups) == 0 {
		_, _ = fmt.Fprintf(w, "%s permits this station no action without an approval.\n", clitext.Plain(host))
		return
	}
	for _, g := range res.Groups {
		end := ""
		if g.Expires != nil {
			end = " until " + g.Expires.Format(time.DateOnly)
		}
		_, _ = fmt.Fprintf(w, "%s permits this station the group %s without an approval%s: %s.\n", clitext.Plain(host),
			clitext.Plain(g.Group), end, clitext.Plain(strings.Join(g.Actions, ", ")))
	}
}

func sendRestartProposal(c *cobra.Command, program *cobracli.Program, b Backend, a control.ControlProposeArgs, key string) error {
	var res control.StationProposal
	if err := coupledCall(c, b, a.Host, control.ControlProposeCommand, a, &res); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "Proposed to %s. Nothing changes there until an administrator of that host applies it.\n", a.Host)
	out := coupledProposalObject(program.Format(), a.Host, res)
	out.Fields = append(out.Fields, output.Field{Name: "run", Value: runProposal},
		output.Field{Name: "station_key", Value: clitext.Text(program.Format(), key)})
	return output.Encode(c.OutOrStdout(), program.Format(), out)
}

// sendOrder runs the restart of a as an order and reports how it ended. It sends the order once.
func sendOrder(c *cobra.Command, program *cobracli.Program, b Backend, a control.ControlProposeArgs, key string) error {
	var raw [16]byte
	_, _ = rand.Read(raw[:]) // never fails
	number := hex.EncodeToString(raw[:])
	args := control.ControlOrderArgs{Host: a.Host, RestartService: a.RestartService, Number: number}
	var res control.StationOrderResult
	err := b.Run(c.Context(), control.CoupledTimeout, control.ControlOrderCommand, args, &res)
	var remote *control.Error
	switch {
	case err == nil:
	case !errors.As(err, &remote):
		// The answer of this host was lost, so the order may be on its way.
		res.State = control.StationOrderUnclear
	case remote.Code == control.CodeOrderNotPermitted || remote.Code == control.CodeOrderNeedsApproval ||
		remote.Code == control.CodeCoupledUnsupported:
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Nothing ran: %s. The restart is sent as a proposal instead.\n", clitext.Plain(remote.Message))
		writeKeyHint(c.ErrOrStderr(), a.Host, key)
		return sendRestartProposal(c, program, b, a, key)
	case remote.Code == control.CodeOrderUsed || remote.Code == control.CodeOrderUnclear:
		res.State = control.StationOrderUnclear
	default:
		return coupledFailure(b, err, a.Host)
	}
	if res.State != control.StationOrderDone && res.State != control.StationOrderFailed {
		res.State = followOrder(c.Context(), b, a.Host, number, res.State)
	}
	out := orderObject(program.Format(), a.Host, number, res.State)
	out.Fields = append(out.Fields,
		output.Field{Name: "action", Value: restartAction},
		output.Field{Name: "args", Value: clitext.ListValue(program.Format(), []string{clitext.Text(program.Format(), a.RestartService)}, " ")},
		output.Field{Name: "run", Value: runDirect})
	if err := output.Encode(c.OutOrStdout(), program.Format(), out); err != nil {
		return err
	}
	return orderEnd(b, a.Host, number, res.State)
}

// followOrder asks for the state of the order until it ended or orderWait is over, and returns the last one known.
func followOrder(ctx context.Context, b Backend, host, number, state string) string {
	ctx, cancel := context.WithTimeout(ctx, orderWait)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return state
		case <-time.After(orderPoll):
		}
		var res control.StationOrderResult
		args := control.ControlOrderStatusArgs{Host: host, Number: number}
		if b.Run(ctx, control.CoupledTimeout, control.ControlOrderStatusCommand, args, &res) != nil {
			// A host that restarts its SSH service, or an order that has not arrived yet: ask again.
			continue
		}
		if state = res.State; state != control.StationOrderRunning {
			return state
		}
	}
}

// orderEnd is the failure of an order that did not end well, nil for one that is done.
func orderEnd(b Backend, host, number, state string) error {
	message := "the action failed on " + clitext.Plain(host) + "; why is shown on that host only"
	switch state {
	case control.StationOrderDone:
		return nil
	case control.StationOrderRunning:
		message = "the order is still running on " + clitext.Plain(host)
	case control.StationOrderUnclear:
		message = "it is unclear whether the action ran on " + clitext.Plain(host)
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: message, NextStep: onThisHost(b, "Ask with 'qhost control order "+number+
		" --host "+clitext.Plain(host)+"' or look at that host; do not send it again before you know.")}
}

func orderObject(format output.Format, host, number, state string) output.Object {
	return output.Object{Fields: []output.Field{{Name: "host", Value: clitext.Text(format, host)},
		{Name: "number", Value: clitext.Text(format, number)}, {Name: "state", Value: clitext.Text(format, state)}}}
}

func newAllowedCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	c := &cobra.Command{
		Use:   "allowed",
		Short: "Show what a coupled host permits this host to run without an approval",
		Long: "allowed asks a coupled host which groups of actions it permits this station without an approval, with their actions and\n" +
			"the last day of each, and shows station_key, the fingerprint of the key the host holds of this station. An administrator\n" +
			"there gives a group with 'sudo qhost control permission add', naming that fingerprint with --key, and takes it with\n" +
			"'sudo qhost control permission remove'. permitted is some, none when every action needs an approval, or unknown when\n" +
			"the host does not answer the question; station_key is shown in each case." + coupledHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			b, err := env.openCoupled(c, "allowed", host, nil)
			if err != nil {
				return err
			}
			defer b.Close()
			key, err := stationKey(c, b, host)
			if err != nil {
				return err
			}
			var res control.StationPermissionsResult
			failed := coupledCall(c, b, host, control.ControlPermissionsCommand, control.ControlPermissionsArgs{Host: host}, &res)
			if failed == nil && len(res.Groups) == 0 {
				writePermissions(c.ErrOrStderr(), host, res)
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), allowedObject(program.Format(), host, key, res, failed == nil)); err != nil {
				return err
			}
			return failed
		},
	}
	addCoupledHostFlag(c, &host)
	return c
}

// allowedObject is what host permits this station; without known its groups are unknown, not empty.
func allowedObject(format output.Format, host, key string, res control.StationPermissionsResult, known bool) output.Object {
	var groups, actions, expires any
	// permitted says which of the three it is, since empty lists are left out of the output.
	permitted := "unknown"
	if known {
		if permitted = "none"; len(res.Groups) > 0 {
			permitted = "some"
		}
		var g, a, e []string
		for _, p := range res.Groups {
			g = append(g, clitext.Text(format, p.Group))
			for _, action := range p.Actions {
				a = append(a, clitext.Text(format, action))
			}
			if p.Expires != nil {
				e = append(e, clitext.Text(format, p.Group)+" "+p.Expires.Format(time.DateOnly))
			}
		}
		groups, actions, expires = clitext.ListValue(format, g, " "), clitext.ListValue(format, a, " "), clitext.ListValue(format, e, ", ")
	}
	return output.Object{Fields: []output.Field{{Name: "host", Value: clitext.Text(format, host)},
		{Name: "permitted", Value: permitted}, {Name: "groups", Value: groups}, {Name: "actions", Value: actions}, {Name: "expires", Value: expires},
		{Name: "station_key", Value: clitext.Text(format, key)}}}
}

func newOrderCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	c := &cobra.Command{
		Use:   "order <number>",
		Short: "Show how an order this host sent to a coupled host stands",
		Long: "order asks a coupled host how the order with <number>, shown by 'qhost control propose restart-service', stands: running,\n" +
			"done, failed or unclear. Why one failed is shown on that host only. It never sends an order again." + coupledHelp,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			b, err := env.openCoupled(c, "order", host, nil)
			if err != nil {
				return err
			}
			defer b.Close()
			var res control.StationOrderResult
			if err := coupledCall(c, b, host, control.ControlOrderStatusCommand, control.ControlOrderStatusArgs{Host: host, Number: args[0]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), orderObject(program.Format(), host, res.Number, res.State))
		},
	}
	addCoupledHostFlag(c, &host)
	return c
}
