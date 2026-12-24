package controlcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

const recoveryNote = "Keep the recovery key now, apart from this computer: it is shown only this once. It is the only way in when you forget the passphrase."

// own is the own control station of the person as the backend of the commands. It asks for the passphrase at the
// terminal, answers in this process and locks at the end of the command.
type own struct {
	env     Env
	dir     string
	station *ownstation.Station
	ctx     context.Context
	stop    context.CancelFunc
}

func (o *own) Own() bool                { return true }
func (o *own) Allow(string, bool) error { return nil }

// Open starts the network of the station and opens it with the passphrase. The one that couples makes the station on the
// first start; every other command names it.
func (o *own) Open(c *cobra.Command, first bool) error {
	state, err := o.begin(c)
	if err != nil {
		return err
	}
	switch {
	case state == vault.StateAbsent && !first:
		return &cli.Failure{Code: output.CodeNotFound, Message: "this computer has no control station of its own yet",
			NextStep: "Couple it to a host with a token from 'sudo qhost control invite' on that host: 'qhost control redeem' makes the station. " +
				"To take over the hosts of another control station, start with 'qhost control device request'."}
	case state == vault.StateAbsent:
		err = o.create(c)
	case state == vault.StateLocked:
		err = o.unlock(c)
	}
	if err != nil {
		return err
	}
	key, err := o.station.EnsureRecoveryKey()
	if err != nil {
		return o.Failure(err)
	}
	if key != "" {
		o.showRecoveryKey(c, key, "This control station had no recovery key, because making it ended early. A new one was made.")
	}
	return nil
}

func (e Env) refuseAgent() error {
	if e.agent == nil || !e.agent() {
		return nil
	}
	return &cli.Failure{Code: output.CodePermission, Message: "the control station of a person is not for an agent",
		NextStep: "Ask the person who owns this computer to run the command."}
}

// begin refuses an agent and starts the network of the station, which waits for the command.
func (o *own) begin(c *cobra.Command) (vault.State, error) {
	if err := o.env.refuseAgent(); err != nil {
		return vault.StateAbsent, err
	}
	o.ctx, o.stop = signal.NotifyContext(c.Context(), os.Interrupt)
	// What the command asks and runs from here on ends with Ctrl-C.
	c.SetContext(o.ctx)
	var err error
	if o.station, err = ownstation.New(o.ctx, ownstation.Options{Dir: o.dir}); err != nil {
		return vault.StateAbsent, o.Failure(err)
	}
	state, err := o.station.State()
	if err != nil {
		return vault.StateAbsent, o.Failure(err)
	}
	return state, nil
}

// Close ends the work on the network and locks the station.
func (o *own) Close() {
	if o.station != nil {
		o.station.Close()
	}
	if o.stop != nil {
		o.stop()
	}
}

// ask reads one value at the terminal; the command ends with the error of the context when Ctrl-C comes.
func (o *own) ask(prompt string) (string, error) {
	v, err := o.env.Terminal.Hidden(o.ctx, prompt+" (input is hidden): ")
	switch {
	case err == nil && v == "":
		return "", clitext.UsageFailure("the entry is empty", "Run the command again and enter a value.")
	case err != nil:
		return "", o.Failure(err)
	}
	o.env.Secrets.Add(v)
	return v, nil
}

// askNew reads a new passphrase twice.
func (o *own) askNew() (string, error) {
	v, err := o.ask("New passphrase")
	if err != nil {
		return "", err
	}
	again, err := o.ask("Repeat it")
	if err != nil {
		return "", err
	}
	if again != v {
		return "", clitext.UsageFailure("the two entries differ", "Run the command again.")
	}
	return v, nil
}

func (o *own) create(c *cobra.Command) error {
	fmt.Fprintf(c.ErrOrStderr(), "This computer has no control station of its own yet. One is made now in %s, without root and without a service. "+
		"Its keys, the hosts it is coupled to and the backup keys it keeps stay in a vault there, which the passphrase you choose opens.\n", o.dir)
	if o.env.hasService() {
		fmt.Fprintln(c.ErrOrStderr(), "To couple the control station of the host service of this computer instead, press Ctrl-C and run 'sudo qhost control redeem'.")
	}
	pass, err := o.askNew()
	if err != nil {
		return err
	}
	key, err := o.station.Create(pass)
	if key != "" {
		o.showRecoveryKey(c, key, "")
	}
	if err != nil {
		return o.Failure(err)
	}
	return nil
}

func (o *own) unlock(c *cobra.Command) error {
	pass, err := o.ask("Passphrase of your control station")
	if err != nil {
		return err
	}
	if err := o.station.Unlock(pass); err != nil {
		return o.Failure(err)
	}
	return nil
}

// showRecoveryKey shows the key once, on standard error, and then reports it to the redactor, which is not told before: the
// person must see it.
func (o *own) showRecoveryKey(c *cobra.Command, key, why string) {
	w := c.ErrOrStderr()
	if why != "" {
		fmt.Fprintln(w, why)
	}
	fmt.Fprintf(w, "Recovery key: %s\n%s\n", key, recoveryNote)
	o.env.Secrets.Add(key)
}

// Failure gives the errors of the station their words. A refusal of a command the commands handle by its code before.
func (o *own) Failure(err error) error {
	var remote *control.Error
	switch {
	case errors.Is(err, context.Canceled):
		return &cli.Failure{Code: output.CodeRuntime, Message: "interrupted, the control station is locked again", NextStep: "Run the command again.", Cause: err}
	case errors.Is(err, vault.ErrNoTerminal):
		return &cli.Failure{Code: output.CodeUsage, Usage: true, Cause: err, Message: "the control station asks for its passphrase at a terminal, and none is attached",
			NextStep: "Run the command at a terminal. The passphrase is never an argument, an environment variable or standard input."}
	case errors.Is(err, vault.ErrWrongPassphrase), errors.Is(err, vault.ErrWrongRecoveryKey):
		return &cli.Failure{Code: output.CodeAuth, Message: err.Error(), Cause: err, NextStep: "Run the command again with the right one."}
	case errors.Is(err, vault.ErrEmptyPassphrase):
		return clitext.UsageFailure(err.Error(), "Run the command again and enter a value.")
	case errors.Is(err, ownstation.ErrRemains):
		return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err, NextStep: "Put the file back, or move the folder " + o.dir + " away and start afresh."}
	case errors.As(err, &remote) && (remote.Code == control.CodeBadRequest || remote.Code == control.CodeInvalid):
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: remote.Message, Usage: true, Cause: err, NextStep: "Fix the argument and run the command again."}
	case errors.As(err, &remote):
		return &cli.Failure{Code: output.CodeRuntime, Message: remote.Message, Cause: err, NextStep: "Read the message above, correct what it names and run the command again."}
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "the control station cannot do it: " + err.Error(), Cause: err,
		NextStep: "Check the folder " + o.dir + " and its rights, then run the command again."}
}

// Run runs command in this process. The arguments and the answer pass through JSON, as through the channel of the host
// service, so that both give the same.
func (o *own) Run(ctx context.Context, limit time.Duration, command string, args, result any) error {
	core, err := o.station.Core()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	stop := context.AfterFunc(o.ctx, cancel)
	defer stop()
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}
	answer, err := ask(ctx, core, command, raw)
	if err == nil && command == control.HostsCommand {
		// An interrupted round leaves results that say nothing. A change that was made is told as it is.
		err = o.ctx.Err()
	}
	if err != nil || result == nil {
		return err
	}
	if raw, err = json.Marshal(answer); err != nil {
		return err
	}
	return json.Unmarshal(raw, result)
}

// decoded runs with the arguments in raw, which a command of the host service reads the same way.
func decoded[A any](raw json.RawMessage, run func(A) (any, error)) (any, error) {
	var a A
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, control.NewError(control.CodeBadRequest, "the arguments cannot be read")
	}
	return run(a)
}

// ask runs the command with the arguments in JSON.
func ask(ctx context.Context, s *station.Station, command string, raw json.RawMessage) (any, error) {
	none := func(string) {}
	switch command {
	case control.ControlRedeemCommand:
		return decoded(raw, func(a control.RedeemArgs) (any, error) {
			tok, err := station.ReadToken(a.Token)
			if err != nil {
				return nil, err
			}
			return s.Redeem(ctx, tok, a)
		})
	case control.HostsCommand:
		// The results live in the memory of this process only, so there are none that are not asked for now.
		return s.Hosts.Hosts(true)
	case control.ControlRekeyCommand:
		return s.Rekey()
	case control.ControlGroupSetCommand:
		return decoded(raw, func(a control.GroupSetArgs) (any, error) {
			if len(a.Hosts) == 0 {
				return nil, control.NewError(control.CodeBadRequest, "no host is named")
			}
			return struct{}{}, s.SetGroup(a)
		})
	case control.ControlGroupRenameCommand:
		return decoded(raw, func(a control.GroupRenameArgs) (any, error) { return struct{}{}, s.RenameGroup(a) })
	case control.ControlRouteSetCommand:
		return decoded(raw, func(a control.RouteSetArgs) (any, error) { return s.SetRoute(a) })
	case control.ControlRouteClearCommand:
		return decoded(raw, func(a control.RouteClearArgs) (any, error) { return s.ClearRoute(a) })
	case control.ControlProposeCommand:
		return decoded(raw, func(a control.ControlProposeArgs) (any, error) { return s.ProposeChange(a, none) })
	case control.ControlWithdrawCommand:
		return decoded(raw, func(a control.ControlWithdrawArgs) (any, error) { return s.WithdrawChange(a, none) })
	case control.ControlProposalsCommand:
		return decoded(raw, func(a control.ControlProposalsArgs) (any, error) { return s.Proposals(a, none) })
	case control.ControlBackupKeysCommand:
		return decoded(raw, func(a control.ControlBackupKeysArgs) (any, error) { return s.BackupKeys(a) })
	}
	return askDevice(s, command, raw)
}

// askDevice is ask for the commands that reach many hosts, with a new device or a profile, and hands on the rest.
func askDevice(s *station.Station, command string, raw json.RawMessage) (any, error) {
	switch command {
	case control.ControlDeviceRequestCommand:
		return decoded(raw, func(a control.DeviceRequestArgs) (any, error) { return s.RequestDevice(a) })
	case control.ControlDeviceProposeCommand:
		return decoded(raw, func(a control.DeviceProposeArgs) (any, error) { return s.ProposeDevice(a) })
	case control.ControlDeviceImportCommand:
		return decoded(raw, func(a control.DeviceImportArgs) (any, error) { return s.ImportDevice(a) })
	case control.ControlProfileProposeCommand, control.ControlProfileAssignCommand:
		return decoded(raw, func(a control.ProfileProposeArgs) (any, error) {
			format, err := profile.CheckOutgoing(a.Layer, a.Profile)
			if err != nil {
				return nil, control.NewError(control.CodeInvalid, err.Error())
			}
			return s.ProposeProfile(a, format)
		})
	}
	return askOrder(s, command, raw)
}

// askOrder is ask for the commands about what a coupled host permits and about orders, and hands on the rest.
func askOrder(s *station.Station, command string, raw json.RawMessage) (any, error) {
	none := func(string) {}
	switch command {
	case control.ControlPermissionsCommand:
		return decoded(raw, func(a control.ControlPermissionsArgs) (any, error) { return s.Permissions(a, none) })
	case control.ControlStationKeyCommand:
		return decoded(raw, func(a control.ControlPermissionsArgs) (any, error) { return s.StationKey(a, none) })
	case control.ControlOrderCommand:
		return decoded(raw, func(a control.ControlOrderArgs) (any, error) { return s.Order(a, none) })
	case control.ControlOrdersCommand:
		return decoded(raw, func(a control.ControlPermissionsArgs) (any, error) { return s.Orders(a, none) })
	case control.ControlOrderStatusCommand:
		return decoded(raw, func(a control.ControlOrderStatusArgs) (any, error) { return s.OrderStatus(a, none) })
	}
	return askStackOrder(s, command, raw)
}

// askStackOrder is ask for the commands about orders for stacks, and hands on the rest.
func askStackOrder(s *station.Station, command string, raw json.RawMessage) (any, error) {
	none := func(string) {}
	switch command {
	case control.ControlStackAllowedCommand:
		return decoded(raw, func(a control.ControlPermissionsArgs) (any, error) { return s.StackAllowed(a, none) })
	case control.ControlStackOrderCommand:
		return decoded(raw, func(a control.ControlStackOrderArgs) (any, error) { return s.StackOrder(a, none) })
	case control.ControlStackOrderStatusCommand:
		return decoded(raw, func(a control.ControlStackOrderStatusArgs) (any, error) { return s.StackOrderStatus(a, none) })
	case control.ControlStackOrdersCommand:
		return decoded(raw, func(a control.ControlPermissionsArgs) (any, error) { return s.StackOrders(a, none) })
	}
	return askHandover(s, command, raw)
}

// askHandover is ask for the commands about handovers.
func askHandover(s *station.Station, command string, raw json.RawMessage) (any, error) {
	none := func(string) {}
	switch command {
	case control.ControlMovePreviewCommand:
		return decoded(raw, func(a control.ControlMovePreviewArgs) (any, error) { return s.PreviewMove(a, none) })
	case control.ControlHandoverStartCommand:
		return decoded(raw, func(a control.ControlHandoverStartArgs) (any, error) { return s.StartHandover(a, none) })
	case control.ControlHandoverContinueCommand:
		return decoded(raw, func(a control.ControlHandoverArgs) (any, error) { return s.ContinueHandover(a, none) })
	case control.ControlHandoverShowCommand:
		return decoded(raw, func(a control.ControlHandoverArgs) (any, error) { return s.ShowHandover(a, none) })
	case control.ControlHandoverCancelCommand:
		return decoded(raw, func(a control.ControlHandoverArgs) (any, error) { return s.CancelHandover(a, none) })
	}
	return askMove(s, command, raw)
}

// askMove is ask for the commands about moves of several stacks. Without a service a move goes on with each question to
// continue it only.
func askMove(s *station.Station, command string, raw json.RawMessage) (any, error) {
	none := func(string) {}
	switch command {
	case control.ControlMoveStartCommand:
		return decoded(raw, func(a control.ControlMovePreviewArgs) (any, error) { return s.StartMove(a, none) })
	case control.ControlMoveListCommand:
		return s.Moves()
	case control.ControlMoveShowCommand:
		return decoded(raw, func(a control.ControlMoveArgs) (any, error) { return s.ShowMove(a) })
	case control.ControlMoveContinueCommand:
		return decoded(raw, func(a control.ControlMoveArgs) (any, error) { return s.ContinueMove(a, none) })
	case control.ControlMoveCancelCommand:
		return decoded(raw, func(a control.ControlMoveArgs) (any, error) { return s.CancelMove(a, none) })
	}
	return nil, control.NewError(control.CodeUnknownCommand, "the control station does not know the command "+command)
}
