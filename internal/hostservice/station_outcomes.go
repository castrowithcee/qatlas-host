package hostservice

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/auditlog"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

const (
	// orderRetry is the wait after the station runner did not answer or an outcome could not be logged.
	orderRetry = time.Minute
	// maxOrderPoll bounds the wait while an order runs.
	maxOrderPoll = 30 * time.Second
)

// codeChangeUnclear is the code of an entry of a change whose run broke off, beside those of hostRecord.
const codeChangeUnclear = "change-unclear"

// look makes the loop of start ask the runner now.
func (o *stationOrders) look() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// start follows the outcomes of the orders until ctx ends; the returned function waits for that. The runner keeps
// every outcome until it is told that the action log has it and that the channels had it, so none is lost while the host
// service is away. An outcome may be told twice after a crash of the service, never not at all.
func (o *stationOrders) start(ctx context.Context) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for poll := o.poll; ; {
			next, running := o.round(ctx)
			if running {
				next, poll = poll, min(2*poll, maxOrderPoll)
			} else {
				poll = o.poll
			}
			var again <-chan time.Time
			if next > 0 {
				again = time.After(next)
			}
			select {
			case <-ctx.Done():
				return
			case <-o.wake:
				poll = o.poll
			case <-again:
			}
		}
	}()
	return func() { <-done }
}

// finish tells the runner what the channels got while the service stopped.
func (o *stationOrders) finish() { o.confirm(context.Background()) }

// round logs and tells the outcomes the runner has. next is the wait until the next round, 0 for none until look is
// called, and running says that an order still runs.
func (o *stationOrders) round(ctx context.Context) (next time.Duration, running bool) {
	if !o.confirm(ctx) {
		next = orderRetry
	}
	open, err := o.runner.Open(ctx)
	if err != nil {
		// Without its socket there is no runner and no order; a host between two versions has it a moment later.
		if !errors.Is(err, stationrun.ErrNotSent) && ctx.Err() == nil {
			o.s.log.Warn("the outcomes of the orders of the control stations cannot be read", "error", err.Error())
		}
		return orderRetry, false
	}
	for _, out := range open {
		if out.State == control.StationOrderRunning {
			running = true
			continue
		}
		if !o.settle(ctx, out) {
			next = orderRetry
		}
	}
	return next, running
}

// settle writes the outcome to the action log and hands it to the channels, each once.
func (o *stationOrders) settle(ctx context.Context, out stationrun.Outcome) bool {
	o.mu.Lock()
	logged := out.Logged || o.logged[out.Number]
	_, told := o.told[out.Number]
	o.mu.Unlock()
	// The action log holds changes, and an order that found nothing to do made none.
	if !logged && out.Reason != control.OrderReasonNothing {
		for _, e := range o.entries(out) {
			err := o.s.audit.Append(e)
			if err == nil {
				continue
			}
			o.s.log.Warn("cannot write the action log", "error", err.Error())
			// With this error the entry is in the log, so another try would write it twice.
			if _, written := errors.AsType[*kit.RetentionError](err); !written {
				return false
			}
		}
		o.mu.Lock()
		o.logged[out.Number] = true
		o.mu.Unlock()
		o.s.drift.changed()
	}
	// Before the runner is told anything, so that a service that stops in between leaves the rest on its next start.
	if err := o.leaveRest(out); err != nil {
		o.s.log.Warn("cannot store the waiting changes of a profile as a proposal", "error", err.Error())
		return false
	}
	ok := true
	if !out.Logged {
		ok = o.runner.Logged(ctx, out.Number) == nil
	}
	if !told {
		o.tell(ctx, out)
	}
	return ok
}

// entries are the entries of the action log for out, one for each change of the host. An order that assigned a profile made
// that change and those of the run after it.
func (o *stationOrders) entries(out stationrun.Outcome) []auditlog.Fields {
	if out.Profile == nil {
		return []auditlog.Fields{o.entry(out)}
	}
	steps := out.Profile.Steps
	out.State = control.StationOrderDone
	all := []auditlog.Fields{o.entry(out)}
	// The time of the whole run stands at its first entry.
	out.Ended = out.Started
	for _, s := range steps {
		out.Action, out.JournalID, out.Result, out.State = s.Action, s.JournalID, s.Result, control.StationOrderFailed
		if s.Result == control.HostResultApplied {
			out.State = control.StationOrderDone
		}
		all = append(all, o.entry(out))
	}
	return all
}

// entry is the entry of the action log. Its client is the account of the control station, whose id it names.
func (o *stationOrders) entry(out stationrun.Outcome) auditlog.Fields {
	account, _ := control.StationAccountOf(control.StationRolePropose)
	uid, known, err := o.s.db.UID(account.User)
	if err != nil || !known {
		uid = uint32(os.Getuid())
	}
	f := auditlog.Fields{ClientUID: uid, Action: auditlog.OperationHostChange, Result: auditlog.ResultSuccess, Station: out.Station,
		Duration: min(max(out.Ended.Sub(out.Started), 0), auditlog.MaxDuration)}
	if change := (auditlog.Host{ActionID: out.Action, JournalID: out.JournalID}); change.Validate() == nil {
		f.Host = &change
	}
	switch {
	case out.State == control.StationOrderUnclear:
		f.Result, f.ErrorCode = auditlog.ResultFailure, codeChangeUnclear
	case out.State == control.StationOrderDone && f.Host != nil:
	case out.Result == control.HostResultRestored:
		f.Result, f.ErrorCode = auditlog.ResultFailure, codeChangeRestored
	default:
		f.Result, f.ErrorCode = auditlog.ResultFailure, codeChangeFailed
	}
	return f
}

// targetOf is what the action ran on, as the channels name it. The settings of a recipe, such as an e-mail address, stay
// on the host, and the checksum of a profile tells nobody anything.
func targetOf(out stationrun.Outcome) string {
	args := out.Args
	if strings.HasPrefix(out.Action, "recipe.") || out.Action == hostproposal.ProfileAction {
		args = args[:min(len(args), 1)]
	}
	return strings.Join(args, " ")
}

// tell hands the outcome to the channels of the host. One that no channel wants counts as told, and so does one whose
// delivery failed, which the dispatcher logs, unless it failed because the service stops: the next start tells that one.
func (o *stationOrders) tell(ctx context.Context, out stationrun.Outcome) {
	ev := notifier.Event{Type: notifier.EventStationAction, Station: out.Station, Action: out.Action, Unit: targetOf(out),
		JournalID: out.JournalID, Time: out.Ended}
	switch out.State {
	case control.StationOrderDone:
	case control.StationOrderUnclear:
		// The run left no end.
		ev.Cause, ev.Time = notifier.CauseActionUnclear, out.Started
	default:
		ev.Cause = notifier.CauseActionFailed
	}
	had := func(delivered bool) {
		if delivered || ctx.Err() == nil {
			o.mu.Lock()
			o.told[out.Number] = true
			o.mu.Unlock()
			o.look()
		}
	}
	ev.Delivered = had
	o.mu.Lock()
	o.told[out.Number] = false
	o.mu.Unlock()
	if o.s.notify == nil || !o.s.notify.submit(ev) {
		had(false)
	}
}

// confirm tells the runner of every outcome the channels had, and forgets it then.
func (o *stationOrders) confirm(ctx context.Context) bool {
	o.mu.Lock()
	var numbers []string
	for n, had := range o.told {
		if had {
			numbers = append(numbers, n)
		}
	}
	o.mu.Unlock()
	for _, n := range numbers {
		if err := o.runner.Reported(ctx, n); err != nil {
			if ctx.Err() == nil {
				o.s.log.Warn("the station runner does not take that an outcome was told", "error", err.Error())
			}
			return false
		}
		o.mu.Lock()
		delete(o.told, n)
		delete(o.logged, n)
		o.mu.Unlock()
	}
	return true
}
