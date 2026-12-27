package service

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploylog"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
)

const (
	// stationOrdersDir keeps, in the state directory, the orders of control stations this service ran.
	stationOrdersDir = "station-orders"
	// orderGap is how long no order does the same again.
	orderGap = time.Minute
)

// errOrderTarget: the order is no action on a stack of this deploy service.
var errOrderTarget = errors.New("the order is for no stack of this deploy service")

// stationOrders runs the signed orders of the control stations for the stacks of this deploy service. It decides alone:
// the signature against the key file of root, and a grant of this instance or, for the system engine only, a permission of
// the host. An order runs through the handler of the same command, under the rules of a grant and never past a lock.
type stationOrders struct {
	engine  string
	gate    stationgate.Gate
	grants  *grantService
	eng     *sourceSet
	records stationrecords.Records
	// lookup finds the commands an order stands for and own the containers of the stacks; both are set before run.
	lookup func(command string) (control.Command, bool)
	own    func(ctx context.Context) ([]docker.Container, error)
	// open tells whether the instance answers control stations at all; set before run.
	open func() bool
	// server runs and records them, base ends with the service; both are set by begin.
	server  *server
	base    context.Context
	uid     func() uint32
	running sync.WaitGroup
	log     *slog.Logger
}

func newStationOrders(cfg Config, eng *sourceSet, accounts stationkeys.Accounts, g *grantService, log *slog.Logger) *stationOrders {
	o := &stationOrders{engine: cmp.Or(cfg.Engine, control.EngineSystem), gate: stationgate.System(), grants: g, eng: eng, log: log,
		uid: func() uint32 { return accounts.UID(control.StationRolePropose) }}
	_, o.gate.Now = clockNows(cfg.Clock)
	if rootlessEngine(cfg.Engine) {
		o.gate.HostKeys = stationgate.UsualHostKeys
	}
	if cfg.stationGate != nil {
		cfg.stationGate(&o.gate)
	}
	if rootlessEngine(cfg.Engine) {
		o.gate.Permissions = "" // a permission of the host never reaches the stacks of a user
	}
	if home := cfg.stationHomes[control.StationRolePropose]; home != "" {
		o.gate.Home, o.gate.Owner = home, cfg.stationOwner
	}
	o.records = stationrecords.Records{Owner: uint32(os.Geteuid()), Now: o.gate.Now}
	if cfg.StateDir != "" {
		o.records.Dir = filepath.Join(cfg.StateDir, stationOrdersDir)
	}
	g.station, g.rootless = o.station, rootlessEngine(cfg.Engine)
	return o
}

// station returns the fingerprint of the key the host holds of a control station of the role propose with the mark of its
// coupling; any doubt about a file means none.
func (o *stationOrders) station(id string) (key, coupling string) {
	holder, err := o.gate.Holder(id)
	if err != nil {
		o.log.Warn("the key file of the control stations cannot be used; none of their grants counts", "error", err.Error())
		return "", ""
	}
	return o.coupled(holder)
}

// coupled returns the key of h with the mark of its coupling, no key when the marks cannot be used.
func (o *stationOrders) coupled(h stationgate.Holder) (key, coupling string) {
	coupling, err := o.gate.Coupling(h.ID)
	if err != nil {
		o.log.Warn("the couplings of the control stations cannot be used; none of their grants counts", "error", err.Error())
		return "", ""
	}
	return h.Key, coupling
}

// coupledAgain reports whether the control station of g was removed or invited since, which its mark proves.
func (o *stationOrders) coupledAgain(g control.Grant) bool {
	mark, err := o.gate.Coupling(g.Station)
	return err == nil && mark != "" && mark != g.Coupling
}

// commands are the commands about orders for a control station of the role propose.
func (o *stationOrders) commands() map[string]stationCommand {
	propose := []string{control.StationRolePropose}
	return map[string]stationCommand{
		control.StationStackOrderCommand:       {propose, inStack(changing(o.handleOrder), orderedStack)},
		control.StationStackOrderStatusCommand: {propose, reading(o.handleStatus)},
		control.StationStackOrdersCommand:      {propose, reading(o.handleOrders)},
		control.StationStackAllowedCommand:     {propose, reading(o.handleAllowed)},
	}
}

// claimedOrder is what the order in the arguments raw says it is for, unchecked: only the action log uses it.
func claimedOrder(raw json.RawMessage) (control.StackOrder, bool) {
	var a control.StationStackOrderArgs
	if json.Unmarshal(raw, &a) != nil {
		return control.StackOrder{}, false
	}
	return control.StackOrderOf(stationorder.TargetOf(a.Order))
}

func orderedStack(raw json.RawMessage) []string {
	if o, ok := claimedOrder(raw); ok {
		return []string{o.Stack}
	}
	return nil
}

// accepted is a checked order with the station that signed it and the grant it runs under.
type accepted struct {
	stationorder.Order
	holder stationgate.Holder
	target control.StackOrder
	grant  control.Grant
}

// permitted returns the order in data if station signed it for this host and this deploy service and may run it right now.
func (o *stationOrders) permitted(ctx context.Context, station string, data []byte) (accepted, error) {
	order, holder, err := o.gate.Open(ctx, data)
	if err != nil {
		return accepted{}, err
	}
	if order.Station != station {
		return accepted{}, stationorder.ErrStation
	}
	target, ok := control.StackOrderOf(order.Action, order.Args)
	if !ok || target.Engine != o.engine {
		return accepted{}, errOrderTarget
	}
	grant, ok := o.rights(holder)(target.Action, target.Stack)
	if !ok || !o.eng.hasStack(target.Stack) {
		return accepted{}, stationgate.ErrNotAllowed
	}
	return accepted{order, holder, target, grant}, nil
}

// stands reports whether the control station that signed the order still may give it, by the key that signed it. An accepted
// order asks this again before each thing it begins, since it can wait long for its turn.
func (o *stationOrders) stands(a accepted) bool {
	now, err := o.gate.Holder(a.holder.ID)
	if err != nil || now.Key != a.holder.Key {
		return false
	}
	_, ok := o.rights(now)(a.target.Action, a.target.Stack)
	return ok
}

// rights reads once what h may run right now and returns the grant for an action on a stack. A permission of the host counts
// as one without an ID. Nothing is read of the key file: what holds is held against the key of h.
func (o *stationOrders) rights(h stationgate.Holder) func(action, stack string) (control.Grant, bool) {
	if !o.open() {
		return func(string, string) (control.Grant, bool) { return control.Grant{}, false }
	}
	key, coupling := o.coupled(h)
	held := o.grants.heldBy(h.ID, key, coupling)
	group := map[string]bool{}
	if o.gate.Permissions != "" {
		for _, action := range control.GrantActions {
			allowed, err := o.gate.Allowed(h, action)
			if err != nil {
				o.log.Warn("the permissions of the control stations cannot be used; none counts", "error", err.Error())
				break
			}
			group[action] = allowed
		}
	}
	return func(action, stack string) (control.Grant, bool) {
		for _, g := range held {
			if g.AllStacks || g.Action == action && g.Stack == stack {
				g.Action, g.Stack = action, stack
				return g, true
			}
		}
		return control.Grant{Station: h.ID, Action: action, Stack: stack}, group[action]
	}
}

// requestOf is the request of an administrator that does what the order asks for.
func requestOf(o control.StackOrder) (command string, args json.RawMessage) {
	var a any
	switch o.Action {
	case control.GrantActionStackRestart:
		command, a = control.StackRestartCommand, map[string]any{"stack": o.Stack}
	case control.GrantActionContainerRestart:
		command, a = control.ContainerRestartCommand, map[string]any{"name": o.Container}
	case control.GrantActionUpdateCheck:
		command, a = control.UpdatesListCommand, map[string]any{"stack": o.Stack, "refresh": true}
	case control.GrantActionUpdateRun:
		command, a = control.UpdateRunCommand, map[string]any{"stacks": []string{o.Stack}}
	}
	args, _ = json.Marshal(a)
	return command, args
}

func (o *stationOrders) handleOrder(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StationStackOrderArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	res, err := o.accept(ctx, proposals.SubmitterOf(ctx).Station, a.Order)
	if err != nil {
		return nil, o.refusal(err)
	}
	return res, nil
}

// accept checks the order in data and starts it. Its number is on disk and everything is checked again before that, while no
// grant changes: once a grant, a permission or the station is gone, no order is accepted on it, whatever connection is open.
func (o *stationOrders) accept(ctx context.Context, station string, data []byte) (control.StationOrderResult, error) {
	var none control.StationOrderResult
	order, err := o.permitted(ctx, station, data)
	if err != nil {
		return none, err
	}
	command, args := requestOf(order.target)
	if action, stack, ok := o.grants.narrow(ctx, command, args); !ok || action != order.target.Action || stack != order.target.Stack || !o.named(ctx, order.target) {
		return none, stationgate.ErrNotAllowed
	}
	handler, ok := o.lookup(command)
	if !ok || o.base.Err() != nil {
		return none, errors.New("the service does not run orders now")
	}
	o.grants.mu.Lock()
	defer o.grants.mu.Unlock()
	claimed, err := o.records.Claim(order.Order, order.Args, orderGap)
	if err != nil {
		return none, err
	}
	if order, err = o.permitted(ctx, station, data); err != nil {
		claimed.Rec.Reason = control.OrderReasonRefused
		o.finish(claimed, control.StationOrderFailed)
		return none, err
	}
	res := claimed.Rec.Answer()
	o.running.Go(func() { o.carryOut(claimed, order, command, handler.Handle, args) })
	return res, nil
}

// named reports whether the container of t, if it has one, is the exact name of a container of the stack. The engine also
// takes an ID or the start of one, and each spelling would be another order to the gap between two of the same.
func (o *stationOrders) named(ctx context.Context, t control.StackOrder) bool {
	if t.Container == "" {
		return true
	}
	own, err := o.own(ctx)
	return err == nil && slices.ContainsFunc(own, func(ct docker.Container) bool { return ct.Name == t.Container && ct.Labels[projectLabel] == t.Stack })
}

// carryOut runs the request of a claimed order and stores and records how it went.
func (o *stationOrders) carryOut(c *stationrecords.Claimed, order accepted, command string, handle control.Handler, args json.RawMessage) {
	start, g := time.Now(), order.grant
	ctx := engine.OrderedBy(withGrant(o.base, g), "the control station "+g.Station, func() bool { return o.stands(order) })
	state, reason, code := orderOutcome(g.Action, o.server.run(ctx, handle, args))
	if state != control.StationOrderDone && o.base.Err() != nil {
		state, reason, code = control.StationOrderUnclear, "", control.CodeOrderUnclear
	}
	c.Rec.Reason = reason
	o.server.record(deploylog.Fields{ClientUID: o.uid(), Command: command, Class: control.ClassChange, Scope: control.ScopeStack, Stack: g.Stack,
		Grant: g.ID, Station: g.Station, Action: g.Action}, start, code)
	o.finish(c, state)
}

// finish stores the outcome of a claimed order, which reads as unclear without it. The outcome is recorded already.
func (o *stationOrders) finish(c *stationrecords.Claimed, state string) {
	err := o.records.Finish(c, state, "", "")
	if err == nil {
		err = o.records.Note([]string{c.Rec.Number}, true)
	}
	if err != nil {
		o.log.Error("the outcome of an order of a control station cannot be stored", "station", c.Rec.Station, "error", err.Error())
	}
}

// begin takes the context of the service and records the orders whose run broke off with the last one.
func (o *stationOrders) begin(ctx context.Context, srv *server) {
	o.base, o.server = ctx, srv
	recs, err := o.records.Open()
	if err != nil {
		o.log.Warn("the orders of the control stations cannot be read; none runs", "error", err.Error())
	}
	for _, rec := range recs {
		if rec.State == control.StationOrderUnclear {
			target, _ := control.StackOrderOf(rec.Action, rec.Args)
			command, _ := requestOf(target)
			o.server.record(deploylog.Fields{ClientUID: o.uid(), Command: command, Class: control.ClassChange, Scope: control.ScopeStack,
				Stack: target.Stack, Station: rec.Station, Action: target.Action}, time.Now(), control.CodeOrderUnclear)
		}
		if err := o.records.Note([]string{rec.Number}, true); err != nil {
			o.log.Error("the outcome of an order of a control station cannot be stored", "station", rec.Station, "error", err.Error())
		}
	}
}

// refusal is the answer for an order that did not start: a fixed code, since the text can name paths of the host.
func (o *stationOrders) refusal(err error) error {
	code := stationrecords.CodeOf(err)
	switch {
	case code != "":
	case errors.Is(err, stationgate.ErrNotAllowed):
		code = control.CodeOrderNotPermitted
	case errors.Is(err, errOrderTarget):
		code = control.CodeOrderInvalid
	default:
		code = control.CodeOrderUnavailable
		o.log.Warn("an order of a control station cannot be checked or kept", "error", err.Error())
	}
	answer, _ := control.ErrOrder(code)
	return answer
}

func (o *stationOrders) handleStatus(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StationStackOrderStatusArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	rec, err := o.records.Find(proposals.SubmitterOf(ctx).Station, a.Number)
	if err != nil {
		return nil, o.refusal(err)
	}
	return rec.Answer(), nil
}

func (o *stationOrders) handleOrders(ctx context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	orders, err := o.records.List(proposals.SubmitterOf(ctx).Station)
	if err != nil {
		return nil, o.refusal(err)
	}
	return control.StationStackOrdersResult{Orders: orders}.Checked(o.engine), nil
}

// orderOutcome translates the answer of the command behind action into the fixed words of an order and the code for the
// action log, empty for one that is done.
func orderOutcome(action string, resp control.Response) (state, reason, code string) {
	if e := resp.Error; e != nil {
		if orderRefusals[e.Code] {
			reason = control.OrderReasonRefused
		}
		return control.StationOrderFailed, reason, e.Code
	}
	switch action {
	case control.GrantActionContainerRestart:
		var res control.ContainerActionResult
		if json.Unmarshal(resp.Result, &res) != nil || res.NotReady != "" {
			return control.StationOrderFailed, "", codeOrderFailed
		}
	case control.GrantActionUpdateCheck:
		var res control.UpdatesResult
		if json.Unmarshal(resp.Result, &res) != nil || !checkedAll(res) {
			return control.StationOrderFailed, "", codeOrderFailed
		}
	case control.GrantActionUpdateRun:
		return updateOutcome(resp.Result)
	}
	return control.StationOrderDone, "", ""
}

// codeOrderFailed is the code of an action that ran and did not succeed; the log of the service says more.
const codeOrderFailed = "action-failed"

// orderRefusals are the codes of an action that a rule or the state of the stack stopped before it changed anything.
var orderRefusals = map[string]bool{
	control.CodeRunActive: true, control.CodeBusy: true, control.CodeLocalChanges: true, control.CodeNoSuchStack: true, control.CodeUnreadable: true,
	control.CodeNoRepo: true, control.CodePaused: true, control.CodePinned: true, control.CodeStackStopped: true, control.CodeNameCollision: true, control.CodeStartNeedsDeploy: true,
	control.CodeNotUpdatable: true, control.CodeNotRoot: true, control.CodeNotFound: true, control.CodeGitUnsafe: true, control.CodeNoDeployer: true, control.CodeOrderNotPermitted: true,
}

// checkedAll reports whether the registries answered for every version of the stack.
func checkedAll(res control.UpdatesResult) bool {
	for _, s := range res.Stacks {
		for _, it := range s.Items {
			if it.Status == engine.UpdateError {
				return false
			}
		}
		if s.Error != "" || s.Cached {
			return false
		}
	}
	return len(res.Stacks) == 1
}

func updateOutcome(raw json.RawMessage) (state, reason, code string) {
	var res control.UpdateRunResult
	switch err := json.NewDecoder(bytes.NewReader(raw)).Decode(&res); {
	case err != nil || len(res.Stacks) != 1:
		return control.StationOrderFailed, "", codeOrderFailed
	case res.Stacks[0].Error != "":
		return control.StationOrderFailed, control.OrderReasonRefused, codeOrderFailed
	case len(res.Stacks[0].Steps) == 0:
		return control.StationOrderDone, control.OrderReasonNothing, ""
	}
	for i, step := range res.Stacks[0].Steps {
		switch {
		case step.Result == "" && step.Error == "" && i == 0: // not begun: the order did not stand any more
			return control.StationOrderFailed, control.OrderReasonRefused, control.CodeOrderNotPermitted
		case step.Result == "" && (step.Error == "" || step.Error == wayRightEnded):
			return control.StationOrderFailed, "", control.CodeOrderNotPermitted
		}
		if step.Result != engine.ResultSucceeded {
			return control.StationOrderFailed, "", codeOrderFailed
		}
	}
	return control.StationOrderDone, "", ""
}
