package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
)

// coupledHelp ends the long help of every command about the proposals on a coupled host.
const coupledHelp = "\n\n--host is the name 'qhost control hosts' shows. The host service of this host logs in to that host over SSH with the key\n" +
	"of the pairing, accepts only the host key of the pairing and waits up to 20 seconds. It needs the purpose area control\n" +
	"('sudo qhost area on control') and a pairing with the role propose; a host that gave the role read invites this host\n" +
	"again with 'sudo qhost control invite --role propose'. Nothing is kept on this host but an entry in the action log\n" +
	"('qhost audit') with the id this host has there, never the content. An administrator in the group qhost needs no sudo."

// proposeHelp ends the long help of every command that sends a proposal to a coupled host.
const proposeHelp = " Nothing changes on that host until an administrator there applies the proposal with sudo;\n" +
	"that host checks it with its own rules and may refuse it. An open proposal expires after 14 days. If no clear answer comes\n" +
	"back, the proposal may have arrived: it is never sent again by itself, and 'qhost control proposals' shows whether it did.\n" +
	"--reason says in at most 500 characters why, and that administrator reads it first." + coupledHelp

func newControlProposeCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	group := &cobra.Command{
		Use:   "propose",
		Short: "Propose a change to a host this host is coupled to: its updates, a recipe or the restart of a service",
		Long: "propose sends a proposal from this host, as a control station, to a host it is coupled to. There are three: updates\n" +
			"installs all available updates, recipe installs a software recipe, restart-service restarts one service. Restarting the\n" +
			"host itself cannot be proposed." + proposeHelp,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(
		proposeCommand(program, state, cobra.Command{Use: "updates", Args: cobra.NoArgs,
			Short: "Propose to install all available updates on a coupled host",
			Long:  "updates proposes to install all updates that are available on a coupled host when the proposal is applied." + proposeHelp},
			func(a *control.ControlProposeArgs, _ []string) error { a.Updates = true; return nil }),
		proposeCommand(program, state, cobra.Command{Use: "recipe <name>", Args: cobra.ExactArgs(1),
			Short: "Propose to install a software recipe on a coupled host",
			Long: "recipe proposes to install the software recipe <name> on a coupled host with its default settings. 'qhost software list'\n" +
				"shows the recipes this host knows; a recipe that needs settings or a secret is refused here, because an administrator\n" +
				"gives them on that host. A name this host does not know is sent, since the version of qhost there may know it." + proposeHelp},
			func(a *control.ControlProposeArgs, args []string) error {
				if err := hostproposal.CheckRecipeElsewhere(args[0]); err != nil {
					return usageFailure(err.Error(), "Install it on that host with 'sudo qhost software install "+args[0]+"'.")
				}
				a.Recipe = args[0]
				return nil
			}),
		proposeCommand(program, state, cobra.Command{Use: "restart-service <unit>", Args: cobra.ExactArgs(1),
			Short: "Propose to restart a service on a coupled host",
			Long: "restart-service proposes to restart one service on a coupled host, named by its full unit name such as nginx.service.\n" +
				"The service stops and starts again when the proposal is applied. It does not restart the host." + proposeHelp},
			func(a *control.ControlProposeArgs, args []string) error { a.RestartService = args[0]; return nil }))
	return group
}

// proposeCommand completes c, whose change set fills in from the arguments of the command line.
func proposeCommand(program *cobracli.Program, state *notRunning, c cobra.Command, set func(*control.ControlProposeArgs, []string) error) *cobra.Command {
	var a control.ControlProposeArgs
	c.PreRunE = func(*cobra.Command, []string) error { return requireCoupledHost(a.Host) }
	c.RunE = func(c *cobra.Command, args []string) error {
		if err := set(&a, args); err != nil {
			return err
		}
		var res control.StationProposal
		if err := coupledCall(c, state, a.Host, control.ControlProposeCommand, a, &res); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Proposed to %s. Nothing changes there until an administrator of that host applies it.\n", a.Host)
		return output.Encode(c.OutOrStdout(), program.Format(), coupledProposalObject(program.Format(), a.Host, res))
	}
	addCoupledHostFlag(&c, &a.Host)
	c.Flags().StringVar(&a.Reason, "reason", "", "why the change is proposed, at most 500 characters (optional)")
	return &c
}

func newControlProposalsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var host string
	c := &cobra.Command{
		Use:   "proposals",
		Short: "List the proposals of this host on a host it is coupled to, with their state",
		Long: "proposals asks a coupled host for the proposals this host sent it and lists them, the newest first. state is open until an\n" +
			"administrator there decides, then rejected (message is the reason given), approving, applied or failed; withdrawn and\n" +
			"expired are proposals nobody decides any more, and unknown is a state this version does not know. Why a change failed is\n" +
			"shown on that host only." + coupledHelp,
		Args:    cobra.NoArgs,
		PreRunE: func(*cobra.Command, []string) error { return requireCoupledHost(host) },
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.StationProposalsResult
			if err := coupledCall(c, state, host, control.ControlProposalsCommand, control.ControlProposalsArgs{Host: host}, &res); err != nil {
				return err
			}
			if res.More {
				_, _ = fmt.Fprintln(c.ErrOrStderr(), "Older proposals are left out.")
			}
			return output.Encode(c.OutOrStdout(), program.Format(), coupledProposals(program.Format(), res.Proposals))
		},
	}
	addCoupledHostFlag(c, &host)
	return c
}

func newControlWithdrawCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var host string
	c := &cobra.Command{
		Use:   "withdraw <id>",
		Short: "Withdraw an open proposal of this host on a host it is coupled to",
		Long: "withdraw closes an open proposal this host sent to a coupled host; 'qhost control proposals' shows the ids. A proposal that\n" +
			"is decided already stays as it is." + coupledHelp,
		Args:    cobra.ExactArgs(1),
		PreRunE: func(*cobra.Command, []string) error { return requireCoupledHost(host) },
		RunE: func(c *cobra.Command, args []string) error {
			var res control.StationProposal
			if err := coupledCall(c, state, host, control.ControlWithdrawCommand, control.ControlWithdrawArgs{Host: host, ID: args[0]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), coupledProposalObject(program.Format(), host, res))
		},
	}
	addCoupledHostFlag(c, &host)
	return c
}

func addCoupledHostFlag(c *cobra.Command, host *string) {
	c.Flags().StringVar(host, "host", "", "name of the coupled host as 'qhost control hosts' shows it (required)")
}

func requireCoupledHost(host string) error {
	if err := hostEnv.requireAdmin(); err != nil {
		return err
	}
	if host == "" {
		return usageFailure("--host is required", "List the coupled hosts with 'qhost control hosts' and give the name of one with --host.")
	}
	return nil
}

// coupledCall asks the host service a question about the proposals on the coupled host.
func coupledCall(c *cobra.Command, state *notRunning, host, command string, args, result any) error {
	err := callFor(c.Context(), control.CoupledTimeout, hostEndpoint(), command, args, result)
	if errors.Is(err, client.ErrNotRunning) {
		state.seen = true
	}
	if err != nil {
		return coupledFailure(err, host)
	}
	return nil
}

const coupleAgain = "An administrator of that host makes a new token with 'sudo qhost control invite --role propose', " +
	"and you redeem it here with 'sudo qhost control redeem'."

// coupledRefusals are the diagnostics of the codes of the commands about the proposals on a coupled host.
var coupledRefusals = map[string]refusal{
	control.CodeControlAreaOff: {code: output.CodeRuntime, next: "Run 'sudo qhost area on control', then run the command again."},
	control.CodeNotCoupled:     {code: output.CodeNotFound, next: "List the coupled hosts with 'qhost control hosts' and give the name shown there."},
	control.CodeCoupledReadOnly: {code: output.CodePermission, next: "An administrator of that host removes this station with 'sudo qhost control remove <id>' " +
		"('qhost control list' there shows the id). " + coupleAgain},
	control.CodeCoupledUnreachable: {code: output.CodeUnreachable, next: "Check that the host is on and that this host reaches its SSH port, then run the command again."},
	control.CodeCoupledTimeout:     {code: output.CodeUnreachable, next: "Nothing was proposed or withdrawn. Run the command again in a moment."},
	control.CodeHostKeyMismatch: {code: output.CodeAuth, next: "Check that host before you trust it; something else may answer there. " +
		"If its key changed on purpose, couple again. " + coupleAgain},
	control.CodeCoupledRejected:    {code: output.CodeAuth, next: "The access of this host was removed there. " + coupleAgain},
	control.CodeCoupledInvalid:     {code: output.CodeRuntime, next: "Check the version and the state of qhost on that host with 'qhost doctor' there, then run the command again."},
	control.CodeCoupledUnsupported: {code: output.CodeRuntime, next: "Update qhost on that host, then run the command again."},
	control.CodeInvalid:            {code: output.CodeInvalidRequest, usage: true, next: "Fix the argument and run the command again."},
}

func coupledFailure(err error, host string) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return hostFailure(err)
	}
	list := "'qhost control proposals --host " + plainText(host) + "'"
	r, ok := coupledRefusals[remote.Code]
	switch {
	case remote.Code == control.CodeCoupledRefused:
		r = refusal{code: output.CodeInvalidRequest, next: "Correct what the message names. The proposals on that host: " + list + "."}
	case remote.Code == control.CodeCoupledUnclear:
		r = refusal{code: output.CodeRuntime, next: "Look with " + list + " whether it arrived before you send it again."}
	case !ok:
		return hostFailure(err)
	}
	return &cli.Failure{Code: r.code, Message: remote.Message, NextStep: r.next, Usage: r.usage, Cause: err}
}

var coupledColumns = []string{"id", "state", "action", "args", "reason", "submitted", "expires", "decided", "message"}

func coupledRow(format output.Format, p control.StationProposal, reason string) output.Row {
	args := make([]string, len(p.Args))
	for i, a := range p.Args {
		args[i] = text(format, a)
	}
	return output.Row{"id": text(format, p.ID), "state": text(format, p.State), "action": text(format, p.Action), "args": listValueSep(format, args, " "),
		"reason": reason, "submitted": proposalTime(p.Submitted), "expires": proposalTime(p.Expires), "decided": proposalTime(p.Decided), "message": text(format, p.Message)}
}

func coupledProposals(format output.Format, list []control.StationProposal) output.Collection {
	out := output.Collection{Columns: coupledColumns}
	for _, p := range list {
		out.Rows = append(out.Rows, coupledRow(format, p, reasonCell(format, p.Reason)))
	}
	return out
}

func coupledProposalObject(format output.Format, host string, p control.StationProposal) output.Object {
	row := coupledRow(format, p, text(format, p.Reason))
	fields := []output.Field{{Name: "host", Value: text(format, host)}}
	for _, name := range coupledColumns {
		fields = append(fields, output.Field{Name: name, Value: row[name]})
	}
	return output.Object{Fields: fields}
}
