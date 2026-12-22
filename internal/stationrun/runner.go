package stationrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// Runner answers one request. Its fields are the only ways to the host, so tests replace them.
type Runner struct {
	// Check returns the order in data if its station signed it for this host and may run its action right now.
	Check   func(ctx context.Context, data []byte) (stationorder.Order, error)
	Records Records
	// Network says that this is the runner with network. It runs the orders that need one and nothing else, and the other
	// runner never runs those.
	Network bool
	// Services reads the services of the host and Packages its packages.
	Services hostservices.Reader
	Packages pkgmgr.Env
	// Journal opens the journal of the host changes and Changes the runner on it for an order of station.
	Journal func() (*hostchange.Journal, error)
	Changes func(j *hostchange.Journal, station string) *hostchange.Runner
	// Log receives one line per request that runs or refuses an order.
	Log io.Writer
	// Allowed are the user IDs that may connect besides root. A caller gains nothing by it but to be answered.
	Allowed []uint32
	// LockWait replaces lockWait in tests.
	LockWait time.Duration
}

// ServeConn serves the one request of a connection of the socket. It checks the caller again, next to the rights of the
// socket, ends the answer before an action runs and returns once that is done.
func (r *Runner) ServeConn(ctx context.Context, conn *net.UnixConn) error {
	if uid, err := localipc.PeerUID(conn); err != nil || uid != 0 && !slices.Contains(r.Allowed, uid) {
		r.logf("refused a connection of a user who may not connect")
		// The request is read and dropped, so that closing with it unread does not reset the connection.
		_, _ = io.Copy(io.Discard, io.LimitReader(conn, maxRequest+1))
		return answer(conn, response{Error: control.CodeOrderUnavailable})
	}
	resp, run := r.serve(ctx, conn)
	// The run goes on when nobody takes the answer: the number is used, and its station asks for the state.
	err := answer(conn, resp)
	if run != nil {
		run()
	}
	return err
}

// answer writes resp and ends the answer for every descriptor of the connection.
func answer(conn *net.UnixConn, resp response) error {
	data, err := json.Marshal(resp)
	if err == nil && len(data) > maxResponse {
		err = errors.New("the answer is too large")
	}
	if err == nil {
		_, err = conn.Write(data)
	}
	return errors.Join(err, conn.CloseWrite())
}

// serve answers the request in. run is set once an order is claimed: it runs its action and must be called.
func (r *Runner) serve(ctx context.Context, in io.Reader) (resp response, run func()) {
	raw, err := io.ReadAll(io.LimitReader(in, maxRequest+1))
	var req request
	if err != nil || len(raw) > maxRequest || control.DecodeStrict(raw, &req) != nil {
		return response{Error: control.CodeOrderInvalid}, nil
	}
	if r.Network && req.Task != TaskRun {
		return response{Error: control.CodeOrderInvalid}, nil
	}
	var result any = struct{}{}
	switch req.Task {
	case TaskRun:
		result, run, err = r.order(ctx, req)
	case TaskState:
		var rec Record
		rec, err = r.Records.Find(req.Station, req.Number)
		result = stateOf(rec)
	case TaskList:
		var orders []control.StationOrder
		orders, err = r.Records.List(req.Station)
		result = control.StationOrdersResult{Orders: orders}
	case TaskOpen:
		result, err = r.open()
	case TaskLogged, TaskReported:
		err = r.Records.Note(req.Numbers[:min(len(req.Numbers), maxOpen)], req.Task == TaskReported)
	default:
		return response{Error: control.CodeOrderInvalid}, nil
	}
	if err != nil {
		code := codeOf(err)
		if code == control.CodeOrderUnavailable || req.Task == TaskRun {
			r.logf("task %s: %s: %v", req.Task, code, err)
		}
		return response{Error: code}, nil
	}
	data, err := json.Marshal(result)
	if err != nil {
		return response{Error: control.CodeOrderUnavailable}, run
	}
	return response{Result: data}, run
}

func (r *Runner) open() (outcomes, error) {
	recs, err := r.Records.Open()
	out := outcomes{Outcomes: []Outcome{}}
	for _, rec := range recs[:min(len(recs), maxOpen)] {
		out.Outcomes = append(out.Outcomes, Outcome{Number: rec.Number, Station: rec.Station, Action: rec.Action, Args: rec.Args,
			State: rec.State, Started: rec.Started, Ended: rec.Ended, JournalID: rec.JournalID, Result: rec.Result, Reason: rec.Reason, Logged: rec.Logged})
	}
	return out, err
}

// order checks the order of req and claims it. Everything that decides about it is checked under the lock of the journal,
// which every change of the host holds, the removal of a permission or a station included: once such a change is done, no
// order runs on what was before. The lock ends with the returned run.
func (r *Runner) order(ctx context.Context, req request) (_ State, run func(), err error) {
	if err := r.permitted(ctx, req, nil); err != nil {
		return State{}, nil, err
	}
	journal, err := r.Journal()
	if err != nil {
		return State{}, nil, err
	}
	wait := lockWait
	if r.LockWait > 0 {
		wait = r.LockWait
	}
	unlock, err := journal.LockWithin(wait)
	if err != nil {
		return State{}, nil, err
	}
	defer func() {
		if run == nil {
			unlock()
		}
	}()
	var o stationorder.Order
	if err := r.permitted(ctx, req, &o); err != nil {
		return State{}, nil, err
	}
	ready, ok := direct[o.Action]
	if !ok {
		return State{}, nil, &Error{control.CodeOrderNeedsApproval}
	}
	args, gap, err := ready(ctx, r, o.Args)
	if err != nil {
		return State{}, nil, err
	}
	changes := r.Changes(journal, o.Station)
	if !allSecurity(o.Action, args) {
		if _, err := changes.Registry.Preview(o.Action, args); err != nil {
			return State{}, nil, err
		}
	}
	c, err := r.Records.Claim(o, args, gap)
	if err != nil {
		return State{}, nil, err
	}
	return stateOf(c.rec), func() { defer unlock(); r.carryOut(ctx, changes, c) }, nil
}

// permitted checks the order of req, which must be of the station the request names and for this runner, and stores it
// in o.
func (r *Runner) permitted(ctx context.Context, req request, o *stationorder.Order) error {
	got, err := r.Check(ctx, req.Order)
	if err != nil {
		return err
	}
	if got.Station != req.Station {
		return stationorder.ErrStation
	}
	if stationperms.NeedsNetwork(got.Action) != r.Network {
		return fmt.Errorf("%w: %s belongs to the other runner", &Error{control.CodeOrderUnavailable}, got.Action)
	}
	if o != nil {
		*o = got
	}
	return nil
}

// carryOut runs the action of a claimed order and stores how it went. A run that was broken off is unclear: its command
// may have reached systemd.
func (r *Runner) carryOut(ctx context.Context, changes *hostchange.Runner, c *claim) {
	res, nothing, err := r.apply(ctx, changes, c.rec)
	state := stateFailed
	switch {
	case nothing:
		state, c.rec.Reason = stateDone, control.OrderReasonNothing
	case err == nil && res.Entry.Result == hostchange.ResultApplied:
		state = stateDone
	case ctx.Err() != nil:
		state = stateUnclear
	default:
		c.rec.Reason = reasonOf(err)
	}
	c.rec.RestartNeeded = r.restartNeeded(c.rec.Action)
	r.logf("order of the control station %s: %s %q: %s, journal entry %q", c.rec.Station, c.rec.Action, c.rec.Args, state, res.Entry.ID)
	if err != nil || res.Entry.Error != "" || res.Warning != "" {
		r.logf("order of the control station %s: error %v, %s, warning %s", c.rec.Station, err, res.Entry.Error, res.Warning)
	}
	if err := r.Records.Finish(c, state, res.Entry.ID, res.Entry.Result); err != nil {
		r.logf("order of the control station %s: the outcome cannot be stored and reads as unclear: %v", c.rec.Station, err)
	}
}

// apply runs the action of rec. nothing says that there was nothing to do.
func (r *Runner) apply(ctx context.Context, changes *hostchange.Runner, rec Record) (res hostchange.Result, nothing bool, err error) {
	args := rec.Args
	if allSecurity(rec.Action, args) {
		if args, err = r.securityUpdates(ctx); err != nil || len(args) == 0 {
			return res, err == nil, err
		}
	}
	res, err = changes.ApplyHeld(ctx, rec.Action, args)
	return res, false, err
}

// reasonOf is the fixed word for an action that a rule stopped before it changed anything, empty for every other failure.
func reasonOf(err error) string {
	var refused *hostchange.RefusedError
	switch {
	case !errors.As(err, &refused):
		return ""
	case len(refused.Changed) > 0:
		return control.OrderReasonChanged
	}
	return control.OrderReasonRefused
}

// codeOf is the fixed code of an error; only the log of the unit holds its text, which can name paths.
func codeOf(err error) string {
	var own *Error
	var refused *hostchange.RefusedError
	var args *hostchange.ArgumentError
	switch {
	case errors.As(err, &own):
		return own.Code
	case errors.As(err, &refused):
		return control.CodeOrderRefused
	case errors.As(err, &args):
		return control.CodeOrderInvalid
	}
	for known, code := range codes {
		if errors.Is(err, known) {
			return code
		}
	}
	return control.CodeOrderUnavailable
}

var codes = map[error]string{
	stationorder.ErrDamaged: control.CodeOrderInvalid, stationorder.ErrStation: control.CodeOrderInvalid,
	stationorder.ErrSignature: control.CodeOrderInvalid, stationorder.ErrHost: control.CodeOrderInvalid,
	stationorder.ErrExpired: control.CodeOrderExpired, stationorder.ErrTooFar: control.CodeOrderExpired, errRemoved: control.CodeOrderExpired,
	stationgate.ErrNotAllowed: control.CodeOrderNotPermitted,
	errUsed:                   control.CodeOrderUsed,
	errFull:                   control.CodeOrderBusy, hostchange.ErrBusy: control.CodeOrderBusy, errRecent: control.CodeOrderBusy,
	errUnknown: control.CodeOrderUnknown,
}

func (r *Runner) logf(format string, args ...any) {
	if r.Log != nil {
		_, _ = fmt.Fprintf(r.Log, format+"\n", args...)
	}
}
