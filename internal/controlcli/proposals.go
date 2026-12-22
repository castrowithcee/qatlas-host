package controlcli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// coupledHelp ends the long help of every command about the proposals on a coupled host.
const coupledHelp = "\n\n--host is the name 'qhost control hosts' shows. The host service of this host logs in to that host over SSH with the key\n" +
	"of the pairing, accepts only the host key of the pairing and waits up to 20 seconds. It needs the purpose area control\n" +
	"('sudo qhost area on control') and a pairing with the role propose; a host that gave the role read invites this host\n" +
	"again with 'sudo qhost control invite --role propose'. Nothing is kept on this host but an entry in the action log\n" +
	"('qhost audit') with the id this host has there, never the content. An administrator in the group qhost needs no sudo." + ownHelp

// proposeHelp ends the long help of every command that sends a proposal to a coupled host.
const proposeHelp = " Nothing changes on that host until an administrator there applies the proposal with sudo;\n" +
	"that host checks it with its own rules and may refuse it. An open proposal expires after 14 days. If no clear answer comes\n" +
	"back, the proposal may have arrived: it is never sent again by itself, and 'qhost control proposals' shows whether it did.\n" +
	"--reason says in at most 500 characters why, and that administrator reads it first." + coupledHelp

func newProposeCommand(program *cobracli.Program, env Env) *cobra.Command {
	group := &cobra.Command{
		Use:   "propose",
		Short: "Propose a change to a host this host is coupled to: its updates, a recipe, a service or a stack",
		Long: "propose sends a proposal from this host, as a control station, to a host it is coupled to. There are six: updates\n" +
			"installs all available updates, recipe installs a software recipe, restart-service restarts one service, and restart-stack,\n" +
			"update-stack and deploy-stack restart, update within its update rule or deploy one stack. Restarting the host itself cannot be\n" +
			"proposed. Where a coupled host permits this station the restart of services, restart-service runs it at once." + proposeHelp,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(
		proposeCommand(program, env, cobra.Command{Use: "updates", Args: cobra.NoArgs,
			Short: "Propose to install all available updates on a coupled host",
			Long:  "updates proposes to install all updates that are available on a coupled host when the proposal is applied." + proposeHelp},
			func(a *control.ControlProposeArgs, _ []string) error { a.Updates = true; return nil }),
		proposeCommand(program, env, cobra.Command{Use: "recipe <name>", Args: cobra.ExactArgs(1),
			Short: "Propose to install a software recipe on a coupled host",
			Long: "recipe proposes to install the software recipe <name> on a coupled host with its default settings. 'qhost software list'\n" +
				"shows the recipes this host knows; a recipe that needs settings or a secret is refused here, because an administrator\n" +
				"gives them on that host. A name this host does not know is sent, since the version of qhost there may know it." + proposeHelp},
			func(a *control.ControlProposeArgs, args []string) error {
				if err := recipes.CheckElsewhere(args[0]); err != nil {
					return clitext.UsageFailure(err.Error(), "Install it on that host with 'sudo qhost software install "+args[0]+"'.")
				}
				a.Recipe = args[0]
				return nil
			}),
		newRestartServiceCommand(program, env),
		proposeStackCommand(program, env, "restart-stack", control.StackActionRestart, "restarts the containers of the stack"),
		proposeStackCommand(program, env, "update-stack", control.StackActionUpdate,
			"updates the stack to the version its update rule allows and that the last check found ('qhost control stacks' shows it as update); "+
				"that host refuses it when none is offered, and says so"),
		proposeStackCommand(program, env, "deploy-stack", control.StackActionDeploy, "deploys the stack from its source as it is"))
	return group
}

// proposeStackCommand is the command that proposes action for one stack of a coupled host.
func proposeStackCommand(program *cobracli.Program, env Env, name string, action, does string) *cobra.Command {
	var a control.ControlProposeArgs
	var engine string
	c := &cobra.Command{Use: name + " <stack>", Args: cobra.ExactArgs(1),
		Short: "Propose to " + strings.Replace(name, "-stack", "", 1) + " a stack on a coupled host",
		Long: name + " proposes that the deploy service of a coupled host, when the proposal is applied, " + does + ". The stack is named as 'qhost control stacks'\n" +
			"shows it. Without --engine the system engine is meant when it has the stack or no engine has it; when the stack lies in\n" +
			"another engine, or in several, the command stops and names them." + proposeHelp}
	c.RunE = func(c *cobra.Command, args []string) error {
		a.Stack, a.StackAction = args[0], action
		b, err := env.openCoupled(c, name, a.Host, nil)
		if err != nil {
			return err
		}
		defer b.Close()
		if a.Engine, err = stackEngine(c.Context(), b, a.Host, a.Stack, engine); err != nil {
			return err
		}
		var res control.StationStackProposal
		if err := coupledCall(c, b, a.Host, control.ControlProposeCommand, a, &res); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Proposed to %s. Nothing changes there until an administrator of that host applies it.\n", a.Host)
		return output.Encode(c.OutOrStdout(), program.Format(), stackProposalObject(program.Format(), a.Host, res))
	}
	addCoupledHostFlag(c, &a.Host)
	c.Flags().StringVar(&engine, "engine", "", engineUsage)
	c.Flags().StringVar(&a.Reason, "reason", "", "why the change is proposed, at most 500 characters (optional)")
	return c
}

// proposeCommand completes c, whose change set fills in from the arguments of the command line.
func proposeCommand(program *cobracli.Program, env Env, c cobra.Command, set func(*control.ControlProposeArgs, []string) error) *cobra.Command {
	var a control.ControlProposeArgs
	c.RunE = func(c *cobra.Command, args []string) error {
		b, err := env.openCoupled(c, "propose", a.Host, func() error { return set(&a, args) })
		if err != nil {
			return err
		}
		defer b.Close()
		var res control.StationProposal
		if err := coupledCall(c, b, a.Host, control.ControlProposeCommand, a, &res); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Proposed to %s. Nothing changes there until an administrator of that host applies it.\n", a.Host)
		return output.Encode(c.OutOrStdout(), program.Format(), coupledProposalObject(program.Format(), a.Host, res))
	}
	addCoupledHostFlag(&c, &a.Host)
	c.Flags().StringVar(&a.Reason, "reason", "", "why the change is proposed, at most 500 characters (optional)")
	return &c
}

func newProposalsCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	c := &cobra.Command{
		Use:   "proposals",
		Short: "List the proposals of this host on a host it is coupled to, with their state",
		Long: "proposals asks a coupled host for the proposals this host sent it, for the host and for its stacks, and lists them together, the newest\n" +
			"first; for a proposal for a stack, action is stack.restart, stack.update or stack.deploy and engine and stack name the stack.\n" +
			"state is open until an\n" +
			"administrator there decides, then rejected (message is the reason given), approving, applied or failed; withdrawn and\n" +
			"expired are proposals nobody decides any more, and unknown is a state this version does not know. Why a change failed is\n" +
			"shown on that host only." + coupledHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			b, err := env.openCoupled(c, "proposals", host, nil)
			if err != nil {
				return err
			}
			defer b.Close()
			var res control.ControlProposalsResult
			if err := coupledCall(c, b, host, control.ControlProposalsCommand, control.ControlProposalsArgs{Host: host}, &res); err != nil {
				return err
			}
			w := c.ErrOrStderr()
			if res.More || res.StackMore {
				_, _ = fmt.Fprintln(w, "Older proposals are left out.")
			}
			if res.StacksUnavailable {
				_, _ = fmt.Fprintln(w, "The proposals for stacks are "+notAvailable+": that host did not answer the question, as a host of an earlier release; the others are complete.")
			} else if res.StackUnanswered {
				_, _ = fmt.Fprintln(w, "A deploy service did not answer in time, so proposals for its stacks may be missing.")
			}
			return output.Encode(c.OutOrStdout(), program.Format(), coupledProposals(program.Format(), res.Merged()))
		},
	}
	addCoupledHostFlag(c, &host)
	return c
}

func newWithdrawCommand(program *cobracli.Program, env Env) *cobra.Command {
	var host string
	c := &cobra.Command{
		Use:   "withdraw <id>",
		Short: "Withdraw an open proposal of this host on a host it is coupled to",
		Long: "withdraw closes an open proposal this host sent to a coupled host; 'qhost control proposals' shows the ids. An id that\n" +
			"starts with h- is a proposal to the host, one that starts with p- a proposal for a stack, which goes to the deploy service of\n" +
			"its engine; the list names the engine. A proposal that is decided already stays as it is." + coupledHelp,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			b, err := env.openCoupled(c, "withdraw", host, nil)
			if err != nil {
				return err
			}
			defer b.Close()
			if strings.HasPrefix(args[0], control.DeployProposalIDPrefix) {
				return withdrawStack(c, program, b, host, args[0])
			}
			var res control.StationProposal
			if err := coupledCall(c, b, host, control.ControlWithdrawCommand, control.ControlWithdrawArgs{Host: host, ID: args[0]}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), coupledProposalObject(program.Format(), host, res))
		},
	}
	addCoupledHostFlag(c, &host)
	return c
}

// withdrawStack withdraws the proposal for a stack id: the list of the coupled host names its engine.
func withdrawStack(c *cobra.Command, program *cobracli.Program, b Backend, host, id string) error {
	var list control.ControlProposalsResult
	if err := coupledCall(c, b, host, control.ControlProposalsCommand, control.ControlProposalsArgs{Host: host}, &list); err != nil {
		return err
	}
	i := slices.IndexFunc(list.StackProposals, func(p control.StationStackProposal) bool { return p.ID == id })
	if i < 0 {
		return clitext.UsageFailure("no proposal for a stack of this host has the id "+clitext.Plain(id),
			"List them with 'qhost control proposals --host "+clitext.Plain(host)+"'; a proposal that is gone there cannot be withdrawn.")
	}
	var res control.StationStackProposal
	if err := coupledCall(c, b, host, control.ControlWithdrawCommand, control.ControlWithdrawArgs{Host: host, ID: id, Engine: list.StackProposals[i].Engine}, &res); err != nil {
		return err
	}
	return output.Encode(c.OutOrStdout(), program.Format(), stackProposalObject(program.Format(), host, res))
}

func addCoupledHostFlag(c *cobra.Command, host *string) {
	c.Flags().StringVar(host, "host", "", "name of the coupled host as 'qhost control hosts' shows it (required)")
}

// openCoupled opens the backend for a command about the proposals on the coupled host.
// check runs before the backend is made ready, which may ask for a passphrase.
func (e Env) openCoupled(c *cobra.Command, name, host string, check func() error) (Backend, error) {
	b, err := e.open(c, name, "control "+name, false)
	if err != nil {
		return nil, err
	}
	if host == "" {
		b.Close()
		return nil, clitext.UsageFailure("--host is required", "List the coupled hosts with 'qhost control hosts' and give the name of one with --host.")
	}
	if check != nil {
		if err := check(); err != nil {
			b.Close()
			return nil, err
		}
	}
	if err := b.Open(c, false); err != nil {
		b.Close()
		return nil, err
	}
	return b, nil
}

// refusal is the diagnostic of one refusal code.
type refusal struct {
	code  output.Code
	usage bool
	next  string
}

// coupledCall asks the backend a question about the proposals on the coupled host.
func coupledCall(c *cobra.Command, b Backend, host, command string, args, result any) error {
	if err := b.Run(c.Context(), control.CoupledTimeout, command, args, result); err != nil {
		return coupledFailure(b, err, host)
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
	control.CodeOrderInvalid:       {code: output.CodeRuntime, next: "Nothing ran. Check both versions of qhost and the key of this station ('qhost control rekey')."},
	control.CodeOrderExpired:       {code: output.CodeRuntime, next: "Nothing ran. Check the clocks of both hosts, then run the command again."},
	control.CodeOrderRefused:       {code: output.CodeInvalidRequest, next: "Nothing ran. A protection rule of that host refuses the action."},
	control.CodeOrderBusy:          {code: output.CodeRuntime, next: "Nothing ran. Run the command again in a few minutes, or send a proposal with --as-proposal."},
	control.CodeOrderUnavailable:   {code: output.CodeRuntime, next: "Nothing ran. Check that host with 'qhost doctor', or send a proposal with --as-proposal."},
	control.CodeOrderUnknown:       {code: output.CodeNotFound, next: "Check the number. An order that was just sent may still arrive: ask again in a moment."},
	control.CodeInvalid:            {code: output.CodeInvalidRequest, usage: true, next: "Fix the argument and run the command again."},
}

func coupledFailure(b Backend, err error, host string) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return b.Failure(err)
	}
	list := "'qhost control proposals --host " + clitext.Plain(host) + "'"
	r, ok := coupledRefusals[remote.Code]
	switch {
	case remote.Code == control.CodeCoupledRefused:
		r = refusal{code: output.CodeInvalidRequest, next: "Correct what the message names. The proposals on that host: " + list + "."}
	case remote.Code == control.CodeCoupledUnclear:
		r = refusal{code: output.CodeRuntime, next: "Look with " + list + " whether it arrived before you send it again."}
	case !ok:
		if r, ok = relaySteps[remote.Code]; !ok {
			return b.Failure(err)
		}
	}
	return &cli.Failure{Code: r.code, Message: remote.Message, NextStep: onThisHost(b, r.next), Usage: r.usage, Cause: err}
}

var coupledColumns = []string{"id", "state", "action", "args", "reason", "submitted", "expires", "decided", "message"}

// listColumns are those of the list, which has proposals for stacks as well.
var listColumns = []string{"id", "state", "action", "args", "engine", "stack", "reason", "submitted", "expires", "decided", "message"}

func coupledRow(format output.Format, p control.CoupledProposal, reason string) output.Row {
	args := make([]string, len(p.Args))
	for i, a := range p.Args {
		args[i] = clitext.Text(format, a)
	}
	return output.Row{"id": clitext.Text(format, p.ID), "state": clitext.Text(format, p.State), "action": clitext.Text(format, p.Action), "args": clitext.ListValue(format, args, " "),
		"engine": clitext.Text(format, p.Engine), "stack": clitext.Text(format, p.Stack),
		"reason": reason, "submitted": clitext.Time(p.Submitted), "expires": clitext.Time(p.Expires), "decided": clitext.Time(p.Decided), "message": clitext.Text(format, p.Message)}
}

func coupledProposals(format output.Format, list []control.CoupledProposal) output.Collection {
	out := output.Collection{Columns: listColumns}
	for _, p := range list {
		out.Rows = append(out.Rows, coupledRow(format, p, clitext.ReasonCell(format, p.Reason)))
	}
	return out
}

func coupledProposalObject(format output.Format, host string, p control.StationProposal) output.Object {
	merged := control.ControlProposalsResult{StationProposalsResult: control.StationProposalsResult{Proposals: []control.StationProposal{p}}}.Merged()
	return proposalObject(format, host, merged[0], coupledColumns)
}

// stackProposalObject is a proposal for a stack, with the engine and the stack.
func stackProposalObject(format output.Format, host string, p control.StationStackProposal) output.Object {
	merged := control.ControlProposalsResult{StackProposals: []control.StationStackProposal{p}}.Merged()
	return proposalObject(format, host, merged[0], listColumns)
}

func proposalObject(format output.Format, host string, p control.CoupledProposal, columns []string) output.Object {
	row := coupledRow(format, p, clitext.Text(format, p.Reason))
	fields := []output.Field{{Name: "host", Value: clitext.Text(format, host)}}
	for _, name := range columns {
		fields = append(fields, output.Field{Name: name, Value: row[name]})
	}
	return output.Object{Fields: fields}
}
