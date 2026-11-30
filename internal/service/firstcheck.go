package service

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/updates"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// firstCheck asks the registries for a stack once, as soon as a run of it succeeds and nothing is stored about
// its versions yet, so they show without waiting for the maintenance window. It only stores the answer: it
// updates nothing and notifies nobody, whatever the stack's mode and trigger. A registry that limits requests
// or cannot be reached is asked again with a doubled wait, from pollTick up to maxBackoffWait; the repeat
// lives in memory only and ends with the service.
type firstCheck struct {
	log *slog.Logger

	mu     sync.Mutex
	upd    *updatesService // nil until bind
	poll   *pollService    // set before the engine starts
	clock  window.Clock
	ctx    context.Context
	active map[string]bool // stacks with a check or a repeat under way
	busy   int             // checks that are not waiting for a repeat
	wg     sync.WaitGroup
}

func newFirstCheck(log *slog.Logger) *firstCheck {
	return &firstCheck{log: log, active: map[string]bool{}}
}

// bind starts the checks on ctx and returns the function that ends them and waits for them.
func (f *firstCheck) bind(ctx context.Context, upd *updatesService, clock window.Clock) (stop func()) {
	if clock == nil {
		clock = systemClock{}
	}
	ctx, cancel := context.WithCancel(ctx)
	f.mu.Lock()
	f.upd, f.clock, f.ctx = upd, clock, ctx
	f.mu.Unlock()
	return func() {
		cancel()
		f.wg.Wait()
	}
}

// after returns the hook for the events of finished runs that passes each to next and then to the check.
func (f *firstCheck) after(next func(engine.Event)) func(engine.Event) {
	return func(ev engine.Event) {
		next(ev)
		f.event(ev)
	}
}

func (f *firstCheck) event(ev engine.Event) {
	if ev.Kind != engine.ResultSucceeded {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.upd == nil || f.ctx.Err() != nil || f.active[ev.Stack] {
		return
	}
	f.active[ev.Stack] = true
	f.busy++
	f.wg.Add(1)
	go f.run(ev.Stack)
}

func (f *firstCheck) run(name string) {
	defer f.wg.Done()
	defer func() {
		f.mu.Lock()
		delete(f.active, name)
		f.mu.Unlock()
	}()
	busy := true // the event counted the check
	defer func() { f.working(&busy, false) }()
	if snap, err := f.upd.eng.Snapshot(); err != nil || snap.State.Stacks[name].Updates != nil {
		return
	}
	for wait := time.Duration(0); f.query(name); {
		wait = min(max(2*wait, pollTick), maxBackoffWait)
		timer := f.clock.After(wait) // before the log line, so a test that sees the line can move the clock on
		f.log.Info("first update check: the registry limits requests or cannot be reached; asking again", "stack", name, "wait", wait.String())
		f.working(&busy, false)
		select {
		case <-f.ctx.Done():
			return
		case <-timer:
		}
		f.working(&busy, true)
	}
}

// working counts the check in or out of the checks that are not waiting for a repeat.
func (f *firstCheck) working(busy *bool, now bool) {
	if *busy == now {
		return
	}
	*busy = now
	f.mu.Lock()
	defer f.mu.Unlock()
	if now {
		f.busy++
	} else {
		f.busy--
	}
}

// idle tells whether every check has ended or waits for a repeat. Tests only.
func (f *firstCheck) idle() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.busy == 0
}

// query stores the registries' answer for the stack and tells whether it must be asked again.
func (f *firstCheck) query(name string) (again bool) {
	list, err := f.upd.loadStacks(name)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(f.ctx, control.UpdatesRefreshTimeout)
	defer cancel()
	fresh, err := f.upd.detector.Check(ctx, list)
	if err != nil {
		return f.ctx.Err() == nil
	}
	check, ok := fresh[name]
	if !ok {
		return false
	}
	f.poll.unreported(name) // before storing, so the regular check cannot take the stored versions as reported
	if err := f.upd.eng.RecordUpdates(name, check); err != nil {
		f.log.Warn("first update check: the registry check cannot be stored", "stack", name, "error", err)
		return false
	}
	return slices.ContainsFunc(check.Items, updates.Throttled)
}
