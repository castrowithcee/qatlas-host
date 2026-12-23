package service

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// summaryEvery is the time between two messages about a container that fails again and again.
	summaryEvery = failurehistory.PatternSpan
	// readyPatience is how long a stack with such a container may be not ready before that is reported.
	readyPatience = 15 * time.Minute
)

// failureBundler stands between the monitor and the notifications. It finds the containers that fail again and
// again at the same time of day and reports each once; from then on it reports their single failures together
// every summaryEvery, until the container has not failed for failurehistory.PatternSpan. A repair that did not
// help, a failure qhost does not repair any more and a stack that stays not ready are reported all the same. All
// calls come from the monitor, one at a time. Without a history every event passes.
type failureBundler struct {
	history *failurehistory.Store
	send    func(MonitorEvent)
	report  func(recurringFailure)
	log     *slog.Logger

	// calm are the open failures of stacks that only such containers have, told the open failures that were sent.
	calm map[string]calmFailure
	told map[string]time.Time
	// unready are the losses of readiness held back for readyPatience.
	unready map[string]MonitorEvent
}

// calmFailure is an open failure that is not sent; ev is its event once the monitor emitted it.
type calmFailure struct {
	since time.Time
	ev    *MonitorEvent
}

// recurringFailure is what a message about a container tells: the failures since the last one, and whether it
// is a summary of a pattern that was reported before.
type recurringFailure struct {
	failurehistory.Pattern
	failures []time.Time
	summary  bool
	at       time.Time
}

func newFailureBundler(h *failurehistory.Store, send func(MonitorEvent), report func(recurringFailure), log *slog.Logger) *failureBundler {
	return &failureBundler{history: h, send: send, report: report, log: log, calm: map[string]calmFailure{},
		told: map[string]time.Time{}, unready: map[string]MonitorEvent{}}
}

func (b *failureBundler) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), historyWait)
}

// patterns returns the patterns of stack by container. An unreadable history has none, so every event passes.
func (b *failureBundler) patterns(stack string) map[string]failurehistory.Pattern {
	ctx, cancel := b.ctx()
	defer cancel()
	list, err := b.history.Patterns(ctx)
	if err != nil {
		b.warn(stack, err)
		return nil
	}
	out := map[string]failurehistory.Pattern{}
	for _, p := range list {
		if p.Stack == stack {
			out[p.Name] = p
		}
	}
	return out
}

func (b *failureBundler) warn(stack string, err error) {
	b.log.Warn("the recurring failures of the containers cannot be read or stored", "stack", stack, "error", err)
}

// failed takes the containers that were just recorded as failed during the failure of stack that began at since.
// It comes before the event of a new failure, and alone when a further container fails during an open one.
func (b *failureBundler) failed(now time.Time, stack string, since time.Time, names []string) {
	if b == nil || b.history == nil {
		return
	}
	known := b.patterns(stack)
	other := ""
	for _, n := range names {
		if _, ok := known[n]; !ok && !b.detect(now, failurehistory.Container{Stack: stack, Name: n}) && other == "" {
			other = n
		}
	}
	c, open := b.calm[stack]
	open = open && c.since.Equal(since)
	switch {
	case other == "" && since.Equal(now):
		b.calm[stack] = calmFailure{since: since}
	case other != "" && open:
		// The stack has a failure of its own now, so the one kept back is sent for the container that has it.
		delete(b.calm, stack)
		if c.ev != nil {
			ev := *c.ev
			ev.Container, ev.Cause, ev.Finding, ev.Time = maskControl(other), "", nil, now.UTC()
			b.told[stack] = since
			b.send(ev)
		}
	}
}

// detect looks for a pattern of the container, stores it and reports it.
func (b *failureBundler) detect(now time.Time, c failurehistory.Container) bool {
	ctx, cancel := b.ctx()
	defer cancel()
	times, err := b.history.Failures(ctx, c, now.Add(-failurehistory.PatternSpan))
	if err != nil {
		b.warn(c.Stack, err)
		return false
	}
	usual, ok := failurehistory.Recurring(times)
	if !ok {
		return false
	}
	p := failurehistory.Pattern{Container: c, Usual: usual, Reported: now}
	if err := b.history.SetPattern(ctx, p); err != nil {
		b.warn(c.Stack, err)
		return false
	}
	b.log.Warn("container fails again and again at the same time of day; its failures are reported together from now on",
		"stack", c.Stack, "container", c.Name, "failures", len(times), "usual_time", usual.Format("15:04"))
	b.report(recurringFailure{Pattern: p, failures: times, at: now})
	return true
}

// event passes an event of the monitor to the notifications or keeps it back.
func (b *failureBundler) event(ev MonitorEvent) {
	switch {
	case b.history == nil, ev.Outside != nil:
		b.send(ev)
	case ev.Halted:
		delete(b.calm, ev.Stack)
		delete(b.unready, ev.Stack)
		b.told[ev.Stack] = ev.Since
		b.send(ev)
	case ev.Kind == engine.FailureNotReady:
		b.readiness(ev)
	case ev.Recovered:
		quiet := b.quiet(ev)
		delete(b.calm, ev.Stack)
		delete(b.told, ev.Stack)
		if !quiet {
			b.send(ev)
		}
	default:
		if c, ok := b.calm[ev.Stack]; ok && c.since.Equal(ev.Since) && !ev.RepairHalted {
			b.calm[ev.Stack] = calmFailure{since: c.since, ev: &ev}
			return
		}
		delete(b.calm, ev.Stack)
		b.told[ev.Stack] = ev.Since
		b.send(ev)
	}
}

// quiet tells whether the failure that ev ends was kept back. A failure from before the start of the service is
// judged by its container and by whether its repair was halted, which was reported.
func (b *failureBundler) quiet(ev MonitorEvent) bool {
	if at, ok := b.told[ev.Stack]; ok && at.Equal(ev.Since) || ev.RepairHalted {
		return false
	}
	if c, ok := b.calm[ev.Stack]; ok && c.since.Equal(ev.Since) {
		return true
	}
	for name := range b.patterns(ev.Stack) {
		if maskControl(name) == ev.Container {
			return true
		}
	}
	return false
}

// readiness holds back the loss of the readiness of a stack with a pattern. Both events drop out when the stack
// is ready again within readyPatience and one of these containers failed around that time.
func (b *failureBundler) readiness(ev MonitorEvent) {
	if !ev.Recovered {
		if len(b.patterns(ev.Stack)) > 0 {
			b.unready[ev.Stack] = ev
			return
		}
		b.send(ev)
		return
	}
	if held, ok := b.unready[ev.Stack]; ok {
		delete(b.unready, ev.Stack)
		if b.failedAround(ev.Stack, held.Since) {
			return
		}
		b.send(held)
	}
	b.send(ev)
}

// failedAround tells whether a container with a pattern failed at most readyPatience before at, or since.
func (b *failureBundler) failedAround(stack string, at time.Time) bool {
	for _, p := range b.patterns(stack) {
		ctx, cancel := b.ctx()
		times, err := b.history.Failures(ctx, p.Container, at.Add(-readyPatience))
		cancel()
		if err == nil && len(times) > 0 {
			return true
		}
	}
	return false
}

// tick sends what is due at now: a stack that stayed not ready, and the failures of each pattern since its last
// message. It ends the patterns whose container has not failed for failurehistory.PatternSpan.
func (b *failureBundler) tick(now time.Time) {
	if b == nil || b.history == nil {
		return
	}
	for stack, ev := range b.unready {
		if now.Sub(ev.Since) >= readyPatience {
			delete(b.unready, stack)
			b.send(ev)
		}
	}
	ctx, cancel := b.ctx()
	defer cancel()
	list, err := b.history.Patterns(ctx)
	if err != nil {
		b.warn("", err)
		return
	}
	for _, p := range list {
		if err := b.summarize(ctx, now, p); err != nil {
			b.warn(p.Stack, err)
		}
	}
}

func (b *failureBundler) summarize(ctx context.Context, now time.Time, p failurehistory.Pattern) error {
	fresh, err := b.history.Failures(ctx, p.Container, p.Reported)
	if err != nil {
		return err
	}
	if len(fresh) > 0 {
		if now.Sub(p.Reported) < summaryEvery {
			return nil
		}
		p.Reported = now
		if err := b.history.SetPattern(ctx, p); err != nil {
			return err
		}
		b.report(recurringFailure{Pattern: p, failures: fresh, summary: true, at: now})
		return nil
	}
	recent, err := b.history.Failures(ctx, p.Container, now.Add(-failurehistory.PatternSpan))
	if err != nil || len(recent) > 0 {
		return err
	}
	return b.history.EndPattern(ctx, p.Container)
}

// drain sends what is held back, for the end of the service.
func (b *failureBundler) drain() {
	if b == nil {
		return
	}
	for stack, ev := range b.unready {
		delete(b.unready, stack)
		b.send(ev)
	}
}

// recurring queues the notice about a container that fails again and again.
func (n *notifyService) recurring(r recurringFailure) {
	info := &notifier.RecurringInfo{Usual: r.Usual.Format("15:04"), Summary: r.summary, More: max(len(r.failures)-notifier.MaxRecurring, 0)}
	for _, t := range r.failures[info.More:] {
		info.Failures = append(info.Failures, notifier.RecurringTime{At: t.Format("2006-01-02 15:04"), Other: !r.SameTime(t)})
	}
	n.submit(notifier.Event{Type: notifier.EventRecurringFailure, Stack: printable(r.Stack), Container: printable(r.Name),
		Time: r.at, Recurring: info})
}

// withRecurring adds the containers that fail again and again to the status of their stacks, with their failures
// of the last failurehistory.PatternSpan.
func withRecurring(ctx context.Context, h *failurehistory.Store, now time.Time, st control.EngineStatus) control.EngineStatus {
	list := st.Stacks
	if h == nil {
		return st
	}
	ctx, cancel := context.WithTimeout(ctx, historyWait)
	defer cancel()
	patterns, err := h.Patterns(ctx)
	if err != nil {
		return st
	}
	for _, p := range patterns {
		i := slices.IndexFunc(list, func(s control.StackStatus) bool { return s.Name == printable(p.Stack) })
		if i < 0 {
			continue
		}
		if times, err := h.Failures(ctx, p.Container, now.Add(-failurehistory.PatternSpan)); err == nil && len(times) > 0 {
			list[i].Recurring = append(list[i].Recurring, control.RecurringFailure{Container: printable(p.Name), Usual: p.Usual, Failures: times})
		}
	}
	return st
}
