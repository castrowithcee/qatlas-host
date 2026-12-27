package stationrun

import (
	"cmp"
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
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
)

// Runner answers one request. Its fields are the only ways to the host, so tests replace them.
type Runner struct {
	// Check returns the order in data if its station signed it for this host and may run its action right now.
	Check   func(ctx context.Context, data []byte) (stationorder.Order, error)
	Records stationrecords.Records
	// Network says that this is the runner with network. It runs the orders that need one and nothing else, and the other
	// runner never runs those.
	Network bool
	// Services reads the services of the host and Packages its packages.
	Services hostservices.Reader
	Packages pkgmgr.Env
	// Profile is how the runner with network compares a profile with the host. Its registry only plans: what runs is in
	// that of Changes.
	Profile profileoffer.Host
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
		_, _ = io.Copy(io.Discard, io.LimitReader(conn, maxProfileRequest+1))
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

// read decodes the request in; ok is false for one that this runner does not take.
func (r *Runner) read(in io.Reader) (req request, ok bool) {
	most := maxRequest
	if r.Network {
		most = maxProfileRequest
	}
	raw, err := io.ReadAll(io.LimitReader(in, int64(most)+1))
	if err != nil || len(raw) > most || control.DecodeStrict(raw, &req) != nil || len(raw) > req.limit() {
		return req, false
	}
	return req, req.Task == TaskRun || !r.Network && len(req.Profile) == 0
}

// serve answers the request in. run is set once an order is claimed: it runs its action and must be called.
func (r *Runner) serve(ctx context.Context, in io.Reader) (resp response, run func()) {
	req, ok := r.read(in)
	if !ok {
		return response{Error: control.CodeOrderInvalid}, nil
	}
	var result any = struct{}{}
	var err error
	switch req.Task {
	case TaskRun:
		result, run, err = r.order(ctx, req)
	case TaskState:
		var rec stationrecords.Record
		rec, err = r.Records.Find(req.Station, req.Number)
		result = stateOf(rec)
	case TaskList:
		result, err = r.list(req.Station)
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

func (r *Runner) list(station string) (control.StationOrdersResult, error) {
	orders, err := r.Records.List(station)
	for i, o := range orders {
		orders[i].Ports = portsOf(o.Action, o.Args)
	}
	return control.StationOrdersResult{Orders: orders}, err
}

func (r *Runner) open() (outcomes, error) {
	recs, err := r.Records.Open()
	out := outcomes{Outcomes: []Outcome{}}
	for _, rec := range recs[:min(len(recs), maxOpen)] {
		out.Outcomes = append(out.Outcomes, Outcome{Number: rec.Number, Station: rec.Station, Action: rec.Action, Args: rec.Args,
			State: rec.State, Started: rec.Started, Ended: rec.Ended, JournalID: rec.JournalID, Result: rec.Result, Reason: rec.Reason, Profile: rec.Profile, Logged: rec.Logged})
	}
	return out, err
}

// order checks the order of req and claims it. Everything that decides about it is checked under the lock of the journal,
// which every change of the host holds, the removal of a permission or a station included: once such a change is done, no
// order runs on what was before. The lock ends with the returned run.
func (r *Runner) order(ctx context.Context, req request) (_ State, run func(), err error) {
	o, err := r.permitted(ctx, req)
	if err == nil {
		err = checkProfile(o, req.Profile)
	}
	if err != nil {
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
	if o, err = r.permitted(ctx, req); err != nil {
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
	if err := plannable(changes.Registry, o, args, req.Profile); err != nil {
		return State{}, nil, err
	}
	c, err := r.Records.Claim(o, args, gap)
	if err != nil {
		return State{}, nil, err
	}
	return stateOf(c.Rec), func() { defer unlock(); r.carryOut(ctx, changes, c, req.Profile) }, nil
}

// permitted checks the order of req, which must be of the station the request names and for this runner.
func (r *Runner) permitted(ctx context.Context, req request) (stationorder.Order, error) {
	o, err := r.Check(ctx, req.Order)
	switch {
	case err != nil:
		return stationorder.Order{}, err
	case o.Station != req.Station:
		return stationorder.Order{}, stationorder.ErrStation
	case stationperms.NeedsNetwork(o.Action) != r.Network:
		return stationorder.Order{}, fmt.Errorf("%w: %s belongs to the other runner", &Error{control.CodeOrderUnavailable}, o.Action)
	}
	return o, nil
}

// plannable returns why the action of an order cannot be planned with args. The security updates without a name are known
// only once they are read.
func plannable(reg *hostchange.Registry, o stationorder.Order, args []string, text []byte) (err error) {
	switch {
	case o.Action == hostchange.ActionProfileReceive:
		_, err = reg.Describe(o.Action, []string{args[0], o.Station}, text)
	case !allSecurity(o.Action, args):
		_, err = reg.Preview(o.Action, args)
	}
	return err
}

// carryOut runs the action of a claimed order and stores how it went. A run that was broken off is unclear: its command
// may have reached systemd. text is the profile of an order for one.
func (r *Runner) carryOut(ctx context.Context, changes *hostchange.Runner, c *stationrecords.Claimed, text []byte) {
	if c.Rec.Action == hostchange.ActionProfileReceive {
		r.carryOutProfile(ctx, changes, c, text)
		return
	}
	res, nothing, err := r.apply(ctx, changes, c.Rec)
	state := stateFailed
	switch {
	case nothing:
		state, c.Rec.Reason = stateDone, control.OrderReasonNothing
	case err == nil && res.Entry.Result == hostchange.ResultApplied:
		state = stateDone
	case ctx.Err() != nil:
		state = stateUnclear
	default:
		c.Rec.Reason = reasonOf(err)
	}
	c.Rec.RestartNeeded = r.restartNeeded(c.Rec.Action)
	r.logf("order of the control station %s: %s %q: %s, journal entry %q", c.Rec.Station, c.Rec.Action, c.Rec.Args, state, res.Entry.ID)
	if err != nil || res.Entry.Error != "" || res.Warning != "" {
		r.logf("order of the control station %s: error %v, %s, warning %s", c.Rec.Station, err, res.Entry.Error, res.Warning)
	}
	r.finish(c, state, res.Entry)
}

func (r *Runner) finish(c *stationrecords.Claimed, state string, e hostchange.Entry) {
	if err := r.Records.Finish(c, state, e.ID, e.Result); err != nil {
		r.logf("order of the control station %s: the outcome cannot be stored and reads as unclear: %v", c.Rec.Station, err)
	}
}

// apply runs the action of rec. nothing says that there was nothing to do.
func (r *Runner) apply(ctx context.Context, changes *hostchange.Runner, rec stationrecords.Record) (res hostchange.Result, nothing bool, err error) {
	args := rec.Args
	if allSecurity(rec.Action, args) {
		if args, err = r.securityUpdates(ctx); err != nil || len(args) == 0 {
			return res, err == nil, err
		}
	}
	res, err = changes.ApplyHeld(ctx, rec.Action, args, nil)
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
	case errors.Is(err, stationgate.ErrNotAllowed):
		return control.CodeOrderNotPermitted
	case errors.Is(err, hostchange.ErrBusy):
		return control.CodeOrderBusy
	}
	return cmp.Or(stationrecords.CodeOf(err), control.CodeOrderUnavailable)
}

func (r *Runner) logf(format string, args ...any) {
	if r.Log != nil {
		_, _ = fmt.Fprintf(r.Log, format+"\n", args...)
	}
}
