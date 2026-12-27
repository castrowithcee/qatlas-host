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

// How a sent order is followed; tests shorten all.
var (
	orderPoll = 2 * time.Second
	orderWait = 2 * time.Minute
	// longOrderWait is orderWait for a change that installs packages.
	longOrderWait = 15 * time.Minute
)

// announceDirect shows what host permits this station and returns why ch needs a proposal, as directPermission does.
func announceDirect(c *cobra.Command, b Backend, host string, ch directChange) (why string, err error) {
	res, why, err := directPermission(c, b, host, ch)
	if res != nil {
		writePermissions(c.ErrOrStderr(), host, *res)
	}
	return why, err
}

// directPermission is what host permits this station, nil when it cannot say, and why ch needs a proposal, empty when it
// may run directly. A host that cannot say counts as one that permits nothing; a host that cannot be asked fails.
func directPermission(c *cobra.Command, b Backend, host string, ch directChange) (_ *control.StationPermissionsResult, why string, err error) {
	var res control.StationPermissionsResult
	err = b.Run(c.Context(), control.CoupledTimeout, control.ControlPermissionsCommand, control.ControlPermissionsArgs{Host: host}, &res)
	var remote *control.Error
	if errors.As(err, &remote) {
		switch remote.Code {
		case control.CodeCoupledUnsupported, control.CodeUnknownCommand:
			return nil, "the version of qhost there permits no direct run", nil
		case control.CodeCoupledRefused, control.CodeCoupledInvalid:
			return nil, "that host did not say what it permits", nil
		}
	}
	if err != nil {
		return nil, "", coupledFailure(b, err, host)
	}
	if !slices.ContainsFunc(res.Groups, func(g control.StationPermission) bool { return slices.Contains(g.Actions, ch.action) }) {
		why = "that host does not permit this station " + ch.kind + " without an approval"
	}
	return &res, why, nil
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

// writeKeyHint says how an administrator of host permits group, naming the key of this station.
func writeKeyHint(w io.Writer, host, group, key string) {
	if key == "" {
		return
	}
	_, _ = fmt.Fprintf(w, "To permit it, an administrator on %s runs 'sudo qhost control permission add <id> %s --key %s', where <id> is this station in 'qhost control list' there.\n",
		clitext.Plain(host), group, clitext.Plain(key))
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

func sendProposal(c *cobra.Command, program *cobracli.Program, b Backend, a control.ControlProposeArgs, key string) error {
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

// sendOrder runs ch as an order and reports how it ended. It sends the order once.
func sendOrder(c *cobra.Command, program *cobracli.Program, b Backend, a control.ControlProposeArgs, ch directChange, key string) error {
	var raw [16]byte
	_, _ = rand.Read(raw[:]) // never fails
	number := hex.EncodeToString(raw[:])
	args := ch.order
	args.Host, args.Number = a.Host, number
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
		if ch.noProposal != "" {
			writeKeyHint(c.ErrOrStderr(), a.Host, ch.group, key)
			return noProposal(a.Host, ch, clitext.Plain(remote.Message))
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Nothing ran: %s. The change is sent as a proposal instead.\n", clitext.Plain(remote.Message))
		writeKeyHint(c.ErrOrStderr(), a.Host, ch.group, key)
		return sendProposal(c, program, b, a, key)
	case remote.Code == control.CodeOrderUsed || remote.Code == control.CodeOrderUnclear:
		res.State = control.StationOrderUnclear
	default:
		return coupledFailure(b, err, a.Host)
	}
	if res.State != control.StationOrderDone && res.State != control.StationOrderFailed {
		res = followOrder(c.Context(), b, control.ControlOrderStatusCommand, control.ControlOrderStatusArgs{Host: a.Host, Number: number}, res, *ch.wait)
	}
	res.Number = number
	out := orderObject(program.Format(), a.Host, res)
	target := []string{}
	if ch.target != "" {
		target = append(target, clitext.Text(program.Format(), ch.target))
	}
	for _, s := range ch.settings {
		target = append(target, clitext.Text(program.Format(), s))
	}
	out.Fields = append(out.Fields,
		output.Field{Name: "action", Value: ch.action},
		output.Field{Name: "args", Value: clitext.ListValue(program.Format(), target, " ")},
		output.Field{Name: "run", Value: runDirect})
	if err := output.Encode(c.OutOrStdout(), program.Format(), out); err != nil {
		return err
	}
	writeOutcome(c.ErrOrStderr(), a.Host, res)
	return orderEnd(b, a.Host, res)
}

// writeOutcome names what is left to do on host after an order that is done, and what one for a profile did.
func writeOutcome(w io.Writer, host string, res control.StationOrderResult) {
	if res.Profile != nil {
		writeProfileRun(w, host, *res.Profile)
	}
	if res.State != control.StationOrderDone {
		return
	}
	if len(res.Ports) > 0 {
		_, _ = fmt.Fprintf(w, "The software needs %s open on %s. The order opened nothing: an administrator there opens a port with 'sudo qhost host apply firewall.open'.\n",
			clitext.Plain(strings.Join(res.Ports, ", ")), clitext.Plain(host))
	}
	if res.RestartNeeded {
		_, _ = fmt.Fprintf(w, "%s needs a restart to use the updates. An order never restarts it: an administrator there does.\n", clitext.Plain(host))
	}
	if res.Reason == control.OrderReasonNothing {
		_, _ = fmt.Fprintf(w, "There was nothing to do on %s.\n", clitext.Plain(host))
	}
}

// followOrder asks for the order, less and less often, until it ended or wait is over, and returns what is known last.
func followOrder(ctx context.Context, b Backend, command string, args any, last control.StationOrderResult, wait time.Duration) control.StationOrderResult {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for asked := 0; ; asked++ {
		select {
		case <-ctx.Done():
			return last
		case <-time.After(orderPoll * time.Duration(min(1+asked/10, 15))):
		}
		var res control.StationOrderResult
		if b.Run(ctx, control.CoupledTimeout, command, args, &res) != nil {
			// A host that restarts its SSH service, or an order that has not arrived yet: ask again.
			continue
		}
		if last = res; res.State != control.StationOrderRunning {
			return last
		}
	}
}

// orderEnd is the failure of an order that did not end well, nil for one that is done.
func orderEnd(b Backend, host string, res control.StationOrderResult) error {
	message := "the action failed on " + clitext.Plain(host) + "; why is shown on that host only"
	switch {
	case res.State == control.StationOrderDone:
		return nil
	case res.State == control.StationOrderFailed && res.Reason == control.OrderReasonChanged:
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: "a file the change would write was changed by hand on " + clitext.Plain(host) + ", so nothing was changed",
			NextStep: "Send it with --as-proposal: an administrator there sees the difference and decides."}
	case res.State == control.StationOrderFailed && res.Reason == control.OrderReasonRefused:
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: "the state or a rule of " + clitext.Plain(host) + " refuses the change, so nothing was changed; why is shown on that host only",
			NextStep: "Look at that host, or send it with --as-proposal."}
	case res.State == control.StationOrderRunning:
		message = "the order is still running on " + clitext.Plain(host)
	case res.State == control.StationOrderUnclear:
		message = "it is unclear whether the action ran on " + clitext.Plain(host)
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: message, NextStep: onThisHost(b, "Ask with 'qhost control order "+res.Number+
		" --host "+clitext.Plain(host)+"' or look at that host; do not send it again before you know.")}
}

func orderObject(format output.Format, host string, res control.StationOrderResult) output.Object {
	res = res.Bounded()
	out := output.Object{Fields: []output.Field{{Name: "host", Value: clitext.Text(format, host)},
		{Name: "number", Value: clitext.Text(format, res.Number)}, {Name: "state", Value: clitext.Text(format, res.State)},
		{Name: "reason", Value: clitext.Text(format, res.Reason)}, {Name: "ports", Value: clitext.ListValue(format, res.Ports, " ")},
		{Name: "restart_needed", Value: res.RestartNeeded}}}
	if p := res.Profile; p != nil {
		out.Fields = append(out.Fields, output.Field{Name: "aligned", Value: p.Aligned}, output.Field{Name: "waiting", Value: p.Waiting},
			output.Field{Name: "open", Value: p.Open}, output.Field{Name: "proposal", Value: p.Proposal})
	}
	return out
}

func newAllowedCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	c := &cobra.Command{
		Use:   "allowed",
		Short: "Show what a coupled host permits this host to run without an approval",
		Long: "allowed asks a coupled host which groups of actions it permits this station without an approval, with their actions and\n" +
			"the last day of each, what it permits on single stacks as stacks, and shows station_key, the fingerprint of the key the host holds of this station. An administrator\n" +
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
			var stacks control.StationStackAllowedResult
			if failed == nil {
				stacks = allowedStacks(c, b, host)
			}
			if failed == nil && len(res.Groups) == 0 && len(stacks.Stacks) == 0 {
				writePermissions(c.ErrOrStderr(), host, res)
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), allowedObject(program.Format(), host, key, res, stacks, failed == nil)); err != nil {
				return err
			}
			return failed
		},
	}
	addCoupledHostFlag(c, &host)
	return c
}

// allowedObject is what host permits this station; without known its groups are unknown, not empty.
func allowedObject(format output.Format, host, key string, res control.StationPermissionsResult, stacks control.StationStackAllowedResult, known bool) output.Object {
	var groups, actions, expires, perStack any
	// permitted says which of the three it is, since empty lists are left out of the output.
	permitted := "unknown"
	if known {
		if permitted = "none"; len(res.Groups) > 0 || len(stacks.Stacks) > 0 {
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
		perStack = clitext.ListValue(format, stackAllowedEntries(format, stacks), "; ")
		groups, actions, expires = clitext.ListValue(format, g, " "), clitext.ListValue(format, a, " "), clitext.ListValue(format, e, ", ")
	}
	return output.Object{Fields: []output.Field{{Name: "host", Value: clitext.Text(format, host)},
		{Name: "permitted", Value: permitted}, {Name: "groups", Value: groups}, {Name: "actions", Value: actions}, {Name: "expires", Value: expires}, {Name: "stacks", Value: perStack},
		{Name: "station_key", Value: clitext.Text(format, key)}}}
}

func newOrderCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host, engine string
	c := &cobra.Command{
		Use:   "order [number]",
		Short: "Show the direct actions of this host on a coupled host, or how one of them stands",
		Long: "order without a number lists the latest actions this host ran directly on a coupled host, for the host and for its stacks,\n" +
			"the newest first; started is empty where the host gives no time. order with <number>, shown by the 'qhost control propose'\n" +
			"command that sent it, asks how that order stands: running, done, failed or unclear. reason is changed-by-hand when a file\n" +
			"the change would write was changed by hand, refused when the state or a rule of that host, or a permission that is gone,\n" +
			"refuses it, both without any change, and nothing-to-do; everything else about a failure is shown on that host only. ports\n" +
			"are those the software of a recipe needs open, which no order opens, and restart_needed says that the host needs a restart\n" +
			"to use its updates. --engine names the engine of an order for a stack; without it the list of that host says it. It never\n" +
			"sends an order again." + coupledHelp,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			b, err := env.openCoupled(c, "order", host, nil)
			if err != nil {
				return err
			}
			defer b.Close()
			if len(args) == 0 {
				return listOrders(c, program, b, host)
			}
			res, err := orderStatus(c, b, host, engine, args[0])
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), orderObject(program.Format(), host, res))
		},
	}
	addCoupledHostFlag(c, &host)
	c.Flags().StringVar(&engine, "engine", "", "Docker engine of an order for a stack: "+engineIDs)
	return c
}
