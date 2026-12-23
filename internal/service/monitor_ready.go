package service

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// readyCheck is one stack whose readiness is checked in this reading, and the answer.
type readyCheck struct {
	name  string
	st    engine.StackState
	h     stacks.HTTPCheck
	ready bool
	// snap is the engine state after the requests.
	snap engine.Snapshot
}

// readiness checks the own stacks that have an HTTP check, once per reading after the repair attempts: one
// request per stack, all at once, so a slow application holds the reading at most as long as one request of
// the check may take. Only the answer's status counts; nothing of the answer is kept. A change is stored and
// reported, never answered with a restart; a stack still not ready at the end of the observation time of its
// update is rolled back. A stack without an HTTP check has no readiness.
func (m *containerMonitor) readiness(ctx context.Context, dirs map[string]string) {
	if m.HTTPChecks == nil {
		return
	}
	checks := m.HTTPChecks()
	snap, err := m.Engine.Snapshot()
	if err != nil {
		m.streak(err, "the engine state")
		return
	}
	var due []readyCheck
	for _, name := range slices.Sorted(maps.Keys(snap.State.Stacks)) {
		st := snap.State.Stacks[name]
		h, has := checks[name]
		if _, own := dirs[name]; !own {
			continue
		}
		switch {
		case !has && st.Readiness != nil:
			m.recordReadiness(name, st, nil)
		case has && snap.Active[name] == "" && readinessCheckable(st):
			due = append(due, readyCheck{name: name, st: st, h: h})
		}
	}
	probe := m.Probe
	if probe == nil {
		probe = (&compose.Checker{Containers: m.Docker, Rootless: m.Rootless}).Ready
	}
	var wg sync.WaitGroup
	for i := range due {
		wg.Go(func() { due[i].ready = probe(ctx, due[i].name, due[i].h) })
	}
	wg.Wait()
	m.judgeAll(ctx, snap, due)
}

// judgeAll judges the answers of one reading. An action through qhost that began and ended during the requests
// is no loss of readiness either, so a stack whose slot was taken meanwhile is left to the next reading.
func (m *containerMonitor) judgeAll(ctx context.Context, before engine.Snapshot, due []readyCheck) {
	after, err := m.Engine.Snapshot()
	if err != nil {
		m.streak(err, "the engine state")
		return
	}
	now := m.Clock.Now().UTC()
	for _, c := range due {
		if after.Active[c.name] == "" && after.Claims[c.name] == before.Claims[c.name] {
			c.snap = after
			m.judgeReadiness(ctx, now, c)
		}
	}
}

// readinessCheckable tells whether the readiness of a stack is checked: it was deployed and is not stopped
// as a whole or paused. An open container failure goes first, its repair restarts the stack. A run or an
// action through qhost holds the stack's slot and suspends the check as well.
func readinessCheckable(st engine.StackState) bool {
	return st.Deployed != "" && !st.Removed && !st.Down() && st.Paused == nil && st.OperatorPause == nil &&
		st.Failure == nil
}

// stoppedInPart tells whether containers of the stack are, or may be, stopped outside qhost. That the stack is not ready
// is then no loss and no reason to roll an update back.
func (m *containerMonitor) stoppedInPart(c readyCheck) bool {
	return c.snap.State.Stacks[c.name].Outside != nil || len(m.missing[c.name]) > 0 ||
		m.events.stopsOf(c.name, c.snap, m.Clock.Now()).open(m.Clock.Now())
}

// judgeReadiness stores the answer of one check and reports a change. A stack without a stored readiness
// counts as ready, as its last run left it. The engine refuses the answer when a run or action took the
// stack meanwhile; then nothing is reported, and the next reading checks again.
func (m *containerMonitor) judgeReadiness(ctx context.Context, now time.Time, c readyCheck) {
	if !c.ready && m.stoppedInPart(c) {
		return
	}
	prev := c.st.Readiness
	was := prev == nil || prev.Ready
	next := engine.Readiness{Ready: c.ready, Checked: now, Since: now}
	if prev != nil && prev.Ready == c.ready {
		next.Since = prev.Since
	}
	if !m.recordReadiness(c.name, c.st, &next) {
		return
	}
	switch {
	case c.ready && !was:
		m.emit(c.snap, MonitorEvent{Stack: c.name, Kind: engine.FailureNotReady, Recovered: true, Since: prev.Since, Time: now})
	case !c.ready && was:
		m.emit(c.snap, MonitorEvent{Stack: c.name, Kind: engine.FailureNotReady, Since: now, Time: now})
	case !c.ready:
		m.rollbackNotReady(ctx, now, c.name, c.st, prev.Since)
	}
}

// rollbackNotReady rolls back the update under observation of a stack not ready since since, once its
// observation time has ended, as a failure in it is rolled back: a missing backup halts the repair. A stack
// that became not ready only after the end is not rolled back, and neither is one whose repair is halted.
func (m *containerMonitor) rollbackNotReady(ctx context.Context, now time.Time, name string, st engine.StackState, since time.Time) {
	o := st.Observe
	if o == nil || o.Commit != st.Deployed || now.Before(o.Until) || !since.Before(o.Until) ||
		(st.Repair != nil && st.Repair.Halted != nil) {
		return
	}
	var rec engine.Repair
	if st.Repair != nil {
		rec = *st.Repair
	}
	ctx, cancel := context.WithTimeout(ctx, control.StackActionTimeout)
	defer cancel()
	m.rollback(ctx, repairAttempt{stack: name, rec: rec, update: o.Commit,
		failure: engine.Failure{Kind: engine.FailureNotReady, Since: since}})
}

// recordReadiness stores the readiness of a stack read with st and tells whether it was stored.
func (m *containerMonitor) recordReadiness(name string, st engine.StackState, r *engine.Readiness) bool {
	run := ""
	if st.LastRun != nil {
		run = st.LastRun.ID
	}
	stored, err := m.Engine.RecordReadiness(name, run, r)
	if err != nil {
		m.Log.Warn("container monitor cannot store its record", "stack", name, "error", err)
	}
	return stored
}

// httpChecks returns the HTTP checks of the stacks that own their name, by name.
func (s *sourceSet) httpChecks() map[string]stacks.HTTPCheck {
	out := map[string]stacks.HTTPCheck{}
	for _, ref := range s.resolve().owned {
		if r := ref.st.Rules; r != nil && r.Check.HTTP != nil {
			out[ref.st.Name] = *r.Check.HTTP
		}
	}
	return out
}
