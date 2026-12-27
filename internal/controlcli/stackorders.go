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

// stackDirectHelp is the part of the long help of a command about a stack that runs where the coupled host permits it.
const stackDirectHelp = "First it asks that host what it permits this station on its stacks ('qhost control allowed'). It runs directly only\n" +
	"where an administrator of that host permits it with 'sudo qhost grant add --station' or, for all stacks of the system\n" +
	"engine, the permission group stacks ('sudo qhost control permission add'); an administrator with sudo on a rootless\n" +
	"instance allows its stacks. It needs --confirm, on this host root (with sudo, except for your own control station) and\n" +
	"never --agent; without --confirm nothing is sent then. A direct order is sent once, followed until it ends, and never\n" +
	"sent again or turned into a proposal by itself; 'qhost control order <number> --engine <engine>' asks later."

const (
	restartContainerLong = "restart-container <stack> <container> restarts one container of a stack of a coupled host. The container is one of the\n" +
		"names that host gives for the stack; without a name the command lists them. It has no proposal: without the permission\n" +
		"nothing is sent.\n\n" + stackDirectHelp + coupledHelp
	checkStackLong = "check-stack <stack> makes the deploy service of a coupled host check the registries for a stack again, without the\n" +
		"wait between two checks. It has no proposal: without the permission nothing is sent.\n\n" + stackDirectHelp + coupledHelp
)

// stackAction is one order for a stack and how it is told.
type stackAction struct {
	// verb completes "permits this station to ... the stack x".
	verb string
	// proposal is the StackAction of the proposal for the same change, empty for one that has none.
	proposal string
}

var stackActionsByName = map[string]stackAction{
	control.GrantActionStackRestart:     {"restart", control.StackActionRestart},
	control.GrantActionContainerRestart: {"restart a container of", ""},
	control.GrantActionUpdateCheck:      {"check for updates of", ""},
	control.GrantActionUpdateRun:        {"update", control.StackActionUpdate},
}

// stackPermission is what the coupled host lets this station run on a stack. why says why the action of it does not run
// directly, empty when it may; a host that cannot say counts as one that permits nothing, one that cannot be asked fails.
func stackPermission(c *cobra.Command, b Backend, host, engine, stack, action string) (s control.StationStackAllowed, why string, err error) {
	var res control.StationStackAllowedResult
	err = b.Run(c.Context(), control.CoupledTimeout, control.ControlStackAllowedCommand, control.ControlPermissionsArgs{Host: host}, &res)
	var remote *control.Error
	if errors.As(err, &remote) {
		switch remote.Code {
		case control.CodeCoupledUnsupported, control.CodeUnknownCommand:
			return s, "the version of qhost there permits no direct run", nil
		case control.CodeCoupledRefused, control.CodeCoupledInvalid:
			return s, "that host did not say what it permits", nil
		}
	}
	if err != nil {
		return s, "", coupledFailure(b, err, host)
	}
	i := slices.IndexFunc(res.Stacks, func(x control.StationStackAllowed) bool { return x.Engine == engine && x.Stack == stack })
	if i >= 0 && slices.Contains(res.Stacks[i].Actions, action) {
		return res.Stacks[i], "", nil
	}
	why = "that host does not permit this station to " + stackActionsByName[action].verb + " the stack " + clitext.Plain(stack) + " without an approval"
	if res.Unanswered || res.More {
		why = "that host did not say completely what it permits, and nothing it said permits this"
	}
	return s, why, nil
}

// writeStackKeyHint says how an administrator of host permits action, naming the key of this station.
func writeStackKeyHint(w io.Writer, host, engine, stack, action, key string) {
	if key == "" {
		return
	}
	host, stack = clitext.Plain(host), clitext.Plain(stack)
	if engine != control.EngineSystem {
		_, _ = fmt.Fprintf(w, "To permit it, an administrator with sudo on the instance %s of %s runs 'sudo qhost grant add --station <id> --key %s --engine %s %s %s' there.\n",
			clitext.Plain(engine), host, clitext.Plain(key), clitext.Plain(engine), action, stack)
		return
	}
	_, _ = fmt.Fprintf(w, "To permit it, an administrator on %s runs 'sudo qhost grant add --station <id> --key %s %s %s' there, or for all stacks of the system engine "+
		"'sudo qhost control permission add <id> %s --key %s'. <id> is this station in 'qhost control list' there.\n",
		host, clitext.Plain(key), action, stack, control.StationGroupStacks, clitext.Plain(key))
}

// stackFlags are the flags of a command about a stack.
type stackFlags struct {
	host, engine, reason   string
	asProposal, directOnly bool
}

// grantOfChange is the action of a grant behind a change of a stack that may run directly.
var grantOfChange = map[string]string{control.StackActionRestart: control.GrantActionStackRestart, control.StackActionUpdate: control.GrantActionUpdateRun}

// stackChange is restart-stack, update-stack or deploy-stack: direct is the verb of one that may run directly, empty
// for one that is only proposed.
type stackChange struct {
	name, action, direct string
	flags                stackFlags
	gate                 *cobracli.Gate
}

// stackChangeHelp are the short and the long help of a stackChange; does says what it does.
func stackChangeHelp(name, does, direct string) (short, long string) {
	if direct == "" {
		return "Propose to " + strings.Replace(name, "-stack", "", 1) + " a stack on a coupled host",
			name + " proposes that the deploy service of a coupled host, when the proposal is applied, " + does + ". The stack is named as 'qhost control stacks'\n" +
				"shows it. Without --engine the system engine is meant when it has the stack or no engine has it; when the stack lies in\n" +
				"another engine, or in several, the command stops and names them." + proposeHelp
	}
	return strings.ToUpper(direct[:1]) + direct[1:] + " a stack on a coupled host, directly where it permits that, else as a proposal",
		name + " " + does + " on a coupled host. " + stackDirectHelp + " Where it is not permitted, a proposal is sent, which changes nothing until an\n" +
			"administrator there applies it. --as-proposal always sends a proposal, --direct-only never does. The stack is named as\n" +
			"'qhost control stacks' shows it. Without --engine the system engine is meant when it has the stack or no engine has it; when\n" +
			"the stack lies in another engine, or in several, the command stops and names them." + proposeHelp
}

// proposeStackCommand is the command that restarts or updates one stack where the coupled host permits it and else
// proposes it, or with an empty direct the command that only proposes action.
func proposeStackCommand(program *cobracli.Program, env Env, name, action, does, direct string) *cobra.Command {
	ch := &stackChange{name: name, action: action, direct: direct}
	short, long := stackChangeHelp(name, does, direct)
	c := &cobra.Command{Use: name + " <stack>", Args: cobra.ExactArgs(1), Short: short, Long: long,
		RunE: func(c *cobra.Command, args []string) error { return ch.run(c, program, env, args[0]) }}
	addStackFlags(c, &ch.flags)
	c.Flags().StringVar(&ch.flags.reason, "reason", "", "why the change is proposed, at most 500 characters (optional); a direct run has none")
	if direct != "" {
		c.Flags().BoolVar(&ch.flags.asProposal, "as-proposal", false, "send a proposal even where the host permits a direct run")
		c.Flags().BoolVar(&ch.flags.directOnly, "direct-only", false, "fail where a direct run is not permitted, instead of sending a proposal")
		c.MarkFlagsMutuallyExclusive("as-proposal", "direct-only")
		ch.gate = program.AddGate(c, cobracli.Gates{Change: true})
	}
	return c
}

func (ch *stackChange) run(c *cobra.Command, program *cobracli.Program, env Env, stack string) error {
	f := ch.flags
	b, err := env.openCoupled(c, ch.name, f.host, nil)
	if err != nil {
		return err
	}
	defer b.Close()
	engine, err := stackEngine(c.Context(), b, f.host, stack, f.engine)
	if err != nil {
		return err
	}
	propose := control.ControlProposeArgs{Host: f.host, Reason: f.reason, Stack: stack, Engine: engine, StackAction: ch.action}
	if ch.direct == "" {
		return sendStackProposal(c, program, b, propose)
	}
	order := control.ControlStackOrderArgs{Host: f.host, Action: grantOfChange[ch.action], Engine: engine, Stack: stack}
	key, err := stationKey(c, b, f.host)
	if err != nil {
		return err
	}
	_, why, err := stackPermission(c, b, f.host, engine, stack, order.Action)
	if err != nil {
		return err
	}
	lacking := why != ""
	switch {
	case lacking:
	case env.agent != nil && env.agent():
		why = "an agent never runs an action directly"
	case f.asProposal:
		why = "--as-proposal asks for one"
	}
	w := c.ErrOrStderr()
	if why == "" {
		_, _ = fmt.Fprintf(w, "The %s of the stack %s on %s runs directly, without an approval there.\n", ch.direct, clitext.Plain(stack), clitext.Plain(f.host))
		if err := b.Allow("control propose "+ch.name, true); err != nil {
			return err
		}
		return ch.gate.Run(cobracli.Request{Changes: true}, func() error { return sendStackOrder(c, program, b, order, key) })
	}
	if !f.directOnly {
		_, _ = fmt.Fprintf(w, "The %s of the stack %s on %s is sent as a proposal: %s.\n", ch.direct, clitext.Plain(stack), clitext.Plain(f.host), why)
	}
	if lacking {
		writeStackKeyHint(w, f.host, engine, stack, order.Action, key)
	}
	if f.directOnly {
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: "nothing runs directly on " + clitext.Plain(f.host) + " (" + why + "); nothing was sent",
			NextStep: "Run the command without --direct-only to send a proposal."}
	}
	return sendStackProposal(c, program, b, propose)
}

func addStackFlags(c *cobra.Command, f *stackFlags) {
	addCoupledHostFlag(c, &f.host)
	c.Flags().StringVar(&f.engine, "engine", "", engineUsage)
}

func sendStackProposal(c *cobra.Command, program *cobracli.Program, b Backend, a control.ControlProposeArgs) error {
	var res control.StationStackProposal
	if err := coupledCall(c, b, a.Host, control.ControlProposeCommand, a, &res); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.ErrOrStderr(), "Proposed to %s. Nothing changes there until an administrator of that host applies it.\n", a.Host)
	return output.Encode(c.OutOrStdout(), program.Format(), stackProposalObject(program.Format(), a.Host, res))
}

// directOnlyStackCommand is restart-container or check-stack: an action on a stack that has no proposal.
func directOnlyStackCommand(program *cobracli.Program, env Env, cmd cobra.Command, action string) *cobra.Command {
	var f stackFlags
	var gate *cobracli.Gate
	name := strings.Fields(cmd.Use)[0]
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if env.agent != nil && env.agent() {
			return &cli.Failure{Code: output.CodeInvalidRequest, Message: "an agent never runs an action directly, and this one cannot be proposed; nothing was sent",
				NextStep: "A person runs it without --agent."}
		}
		b, err := env.openCoupled(c, name, f.host, nil)
		if err != nil {
			return err
		}
		defer b.Close()
		engine, err := stackEngine(c.Context(), b, f.host, args[0], f.engine)
		if err != nil {
			return err
		}
		order := control.ControlStackOrderArgs{Host: f.host, Action: action, Engine: engine, Stack: args[0]}
		key, err := stationKey(c, b, f.host)
		if err != nil {
			return err
		}
		allowed, why, err := stackPermission(c, b, f.host, engine, args[0], action)
		if err != nil {
			return err
		}
		if why != "" {
			writeStackKeyHint(c.ErrOrStderr(), f.host, engine, args[0], action, key)
			return &cli.Failure{Code: output.CodeInvalidRequest, Message: "it does not run on " + clitext.Plain(f.host) + " (" + why + ") and cannot be proposed; nothing was sent",
				NextStep: "An administrator there permits it first."}
		}
		if action == control.GrantActionContainerRestart {
			if order.Container, err = containerArg(args, allowed); err != nil {
				return err
			}
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "The action on the stack %s of %s runs directly, without an approval there.\n", clitext.Plain(args[0]), clitext.Plain(f.host))
		if err := b.Allow("control propose "+name, true); err != nil {
			return err
		}
		return gate.Run(cobracli.Request{Changes: true}, func() error { return sendStackOrder(c, program, b, order, key) })
	}
	addStackFlags(&cmd, &f)
	gate = program.AddGate(&cmd, cobracli.Gates{Change: true})
	return &cmd
}

// containerArg is the container of args, which has to be one the host named for the stack.
func containerArg(args []string, allowed control.StationStackAllowed) (string, error) {
	names := make([]string, len(allowed.Containers))
	for i, n := range allowed.Containers {
		names[i] = clitext.Plain(n)
	}
	next := "Name one of: " + strings.Join(names, ", ") + "."
	if len(names) == 0 {
		return "", &cli.Failure{Code: output.CodeInvalidRequest, Message: "that host names no container of this stack, so nothing was sent",
			NextStep: "Look at the stack on that host."}
	}
	if len(args) < 2 {
		return "", clitext.UsageFailure("name the container to restart; nothing was sent", next)
	}
	if !slices.Contains(allowed.Containers, args[1]) {
		return "", clitext.UsageFailure("that host names no container "+clitext.Plain(args[1])+" of this stack; nothing was sent", next)
	}
	return args[1], nil
}

// sendStackOrder runs order and reports how it ended. It sends the order once.
func sendStackOrder(c *cobra.Command, program *cobracli.Program, b Backend, order control.ControlStackOrderArgs, key string) error {
	var raw [16]byte
	_, _ = rand.Read(raw[:]) // never fails
	order.Number = hex.EncodeToString(raw[:])
	var res control.StationOrderResult
	err := b.Run(c.Context(), control.CoupledTimeout, control.ControlStackOrderCommand, order, &res)
	var remote *control.Error
	switch {
	case err == nil:
	case !errors.As(err, &remote):
		// The answer of this host was lost, so the order may be on its way.
		res.State = control.StationOrderUnclear
	case remote.Code == control.CodeOrderNotPermitted || remote.Code == control.CodeOrderNeedsApproval ||
		remote.Code == control.CodeCoupledUnsupported:
		writeStackKeyHint(c.ErrOrStderr(), order.Host, order.Engine, order.Stack, order.Action, key)
		next := "An administrator there permits it first."
		if stackActionsByName[order.Action].proposal != "" {
			next = "Run the command with --as-proposal to send a proposal instead."
		}
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: "nothing ran: " + clitext.Plain(remote.Message) + "; no proposal was sent", NextStep: next}
	case remote.Code == control.CodeOrderUsed || remote.Code == control.CodeOrderUnclear:
		res.State = control.StationOrderUnclear
	default:
		return coupledFailure(b, err, order.Host)
	}
	if res.State != control.StationOrderDone && res.State != control.StationOrderFailed {
		wait := orderWait
		if order.Action == control.GrantActionUpdateRun {
			wait = longOrderWait
		}
		status := control.ControlStackOrderStatusArgs{Host: order.Host, Engine: order.Engine, Number: order.Number}
		res = followOrder(c.Context(), b, control.ControlStackOrderStatusCommand, status, res, wait)
	}
	res.Number = order.Number
	format := program.Format()
	out := orderObject(format, order.Host, res)
	out.Fields = append(out.Fields,
		output.Field{Name: "action", Value: order.Action},
		output.Field{Name: "engine", Value: clitext.Text(format, order.Engine)},
		output.Field{Name: "stack", Value: clitext.Text(format, order.Stack)},
		output.Field{Name: "container", Value: clitext.Text(format, order.Container)},
		output.Field{Name: "run", Value: runDirect})
	if err := output.Encode(c.OutOrStdout(), format, out); err != nil {
		return err
	}
	if res.State == control.StationOrderDone && res.Reason == control.OrderReasonNothing {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "There was nothing to do on %s.\n", clitext.Plain(order.Host))
	}
	return stackOrderEnd(b, order.Host, order.Engine, res)
}

// stackOrderEnd is orderEnd for an order on a stack.
func stackOrderEnd(b Backend, host, engine string, res control.StationOrderResult) error {
	if res.State == control.StationOrderFailed && res.Reason == control.OrderReasonRefused {
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: clitext.Plain(host) + " refused the action when its turn came: the permission is gone, or the state or a rule " +
			"of that host refuses it. Nothing was changed", NextStep: "Look with 'qhost control allowed --host " + clitext.Plain(host) + "' and at that host."}
	}
	err := orderEnd(b, host, res)
	var f *cli.Failure
	if errors.As(err, &f) {
		f.NextStep = strings.Replace(f.NextStep, " --host "+clitext.Plain(host)+"'", " --host "+clitext.Plain(host)+" --engine "+clitext.Plain(engine)+"'", 1)
	}
	return err
}

// stackOrders are the latest orders of this station for stacks; a host of an earlier release has none.
func stackOrders(ctx context.Context, b Backend, host string) (res control.StationStackOrdersResult, err error) {
	err = b.Run(ctx, control.CoupledTimeout, control.ControlStackOrdersCommand, control.ControlPermissionsArgs{Host: host}, &res)
	var remote *control.Error
	if errors.As(err, &remote) && (remote.Code == control.CodeCoupledUnsupported || remote.Code == control.CodeUnknownCommand) {
		return control.StationStackOrdersResult{}, nil
	}
	return res, err
}

var orderListColumns = []string{"number", "engine", "action", "args", "state", "reason", "started"}

// listOrders shows the latest orders that the coupled host keeps of this station, for the host and for its stacks.
func listOrders(c *cobra.Command, program *cobracli.Program, b Backend, host string) error {
	w := c.ErrOrStderr()
	var res control.StationOrdersResult
	err := b.Run(c.Context(), control.CoupledTimeout, control.ControlOrdersCommand, control.ControlPermissionsArgs{Host: host}, &res)
	var remote *control.Error
	switch {
	case errors.As(err, &remote) && (remote.Code == control.CodeCoupledUnsupported || remote.Code == control.CodeUnknownCommand):
		_, _ = fmt.Fprintf(w, "%s does not list direct actions, as a host of an earlier release.\n", clitext.Plain(host))
	case err != nil:
		return coupledFailure(b, err, host)
	}
	stacks, err := stackOrders(c.Context(), b, host)
	if err != nil {
		return coupledFailure(b, err, host)
	}
	if stacks.Unanswered {
		_, _ = fmt.Fprintln(w, "A deploy service did not answer in time, so actions on its stacks may be missing.")
	}
	if stacks.More {
		_, _ = fmt.Fprintln(w, "Older actions on stacks are left out.")
	}
	format := program.Format()
	all := append(slices.Clone(res.Orders), stacks.Orders...)
	slices.SortStableFunc(all, func(x, y control.StationOrder) int { return y.Started.Compare(x.Started) })
	out := output.Collection{Columns: orderListColumns}
	for _, o := range all {
		engine, args := "", o.Args
		if t, ok := control.StackOrderOf(o.Action, o.Args); ok {
			engine, args = t.Engine, args[1:]
		}
		started := ""
		if !o.Started.IsZero() {
			started = clitext.Time(o.Started.In(time.UTC))
		}
		// The arguments of an order for a profile end with the checksum of its text, which tells a person nothing.
		if o.Action == control.ActionStationProfile && len(args) > 1 {
			args = args[:1]
		}
		end := control.StationOrderResult{Reason: o.Reason, Profile: o.Profile}.Bounded()
		row := output.Row{"number": clitext.Text(format, o.Number), "engine": clitext.Text(format, engine),
			"action": clitext.Text(format, o.Action), "args": clitext.ListValue(format, clitextAll(format, args), " "),
			"state": clitext.Text(format, o.State), "reason": end.Reason, "started": started}
		if p := end.Profile; p != nil {
			row["aligned"], row["waiting"], row["open"], row["proposal"] = p.Aligned, p.Waiting, p.Open, p.Proposal
			if len(out.Columns) == len(orderListColumns) {
				out.Columns = append(slices.Clone(out.Columns), "aligned", "waiting", "open", "proposal")
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return output.Encode(c.OutOrStdout(), format, out)
}

// orderStatus asks how the order number stands, at the host or, for one the host does not know, at the engine that kept it.
func orderStatus(c *cobra.Command, b Backend, host, engine, number string) (res control.StationOrderResult, err error) {
	if engine == "" {
		err = b.Run(c.Context(), control.CoupledTimeout, control.ControlOrderStatusCommand, control.ControlOrderStatusArgs{Host: host, Number: number}, &res)
		var remote *control.Error
		if !errors.As(err, &remote) || remote.Code != control.CodeOrderUnknown {
			if err != nil {
				err = coupledFailure(b, err, host)
			}
			return res, err
		}
		stacks, listErr := stackOrders(c.Context(), b, host)
		i := slices.IndexFunc(stacks.Orders, func(o control.StationOrder) bool { return o.Number == number })
		if listErr != nil || i < 0 || len(stacks.Orders[i].Args) == 0 {
			return res, coupledFailure(b, err, host)
		}
		engine = stacks.Orders[i].Args[0]
	} else if !control.ValidStationEngine(engine) {
		return res, clitext.UsageFailure("--engine is not valid: "+clitext.Plain(engine), "Give "+engineIDs+".")
	}
	args := control.ControlStackOrderStatusArgs{Host: host, Engine: engine, Number: number}
	return res, coupledCall(c, b, host, control.ControlStackOrderStatusCommand, args, &res)
}

// stackAllowedEntries are the stacks with what this station may run on them, one line each.
func stackAllowedEntries(format output.Format, res control.StationStackAllowedResult) []string {
	out := []string{}
	for _, s := range res.Stacks {
		out = append(out, clitext.Text(format, s.Stack)+" ("+clitext.Text(format, s.Engine)+"): "+clitext.Text(format, strings.Join(s.Actions, " ")))
	}
	return out
}

// allowedStacks is what host permits this station on its stacks. A host of an earlier release and a station that may only
// read permit nothing without a word; another failure is said on standard error.
func allowedStacks(c *cobra.Command, b Backend, host string) (res control.StationStackAllowedResult) {
	err := b.Run(c.Context(), control.CoupledTimeout, control.ControlStackAllowedCommand, control.ControlPermissionsArgs{Host: host}, &res)
	var remote *control.Error
	w := c.ErrOrStderr()
	switch {
	case errors.As(err, &remote) && (remote.Code == control.CodeCoupledUnsupported || remote.Code == control.CodeUnknownCommand || remote.Code == control.CodeCoupledReadOnly):
		return control.StationStackAllowedResult{}
	case err != nil:
		_, _ = fmt.Fprintf(w, "What %s permits on its stacks could not be read.\n", clitext.Plain(host))
		return control.StationStackAllowedResult{}
	}
	if res.Unanswered {
		_, _ = fmt.Fprintln(w, "A deploy service did not answer, so permitted actions on its stacks may be missing.")
	}
	if res.More {
		_, _ = fmt.Fprintln(w, "More stacks with permitted actions than shown are left out.")
	}
	return res
}
