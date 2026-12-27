package service

import (
	"maps"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// During names the work of another stack of the same engine that ran, or ended at most one reading before,
// when the monitor found an event. The link is in time only; it says nothing about a cause.
type During struct {
	Stack string
	// Run is the id of the run; Action is the label of work under the run slot that is no run. One is set.
	Run, Action string
}

// duringWork finds the work of another stack than stack that is going on in snap at now or ended within
// window before: a run in progress first, then an action, then the latest finished run.
func duringWork(snap engine.Snapshot, stack string, now time.Time, window time.Duration) During {
	names := slices.Sorted(maps.Keys(snap.Active))
	for _, n := range names {
		if r := snap.Runs[n]; n != stack && r != "" {
			return During{Stack: n, Run: r}
		}
	}
	for _, n := range names {
		if a := snap.Active[n]; n != stack && a != "" && snap.Runs[n] == "" {
			return During{Stack: n, Action: a}
		}
	}
	var best During
	var bestEnd time.Time
	for _, n := range slices.Sorted(maps.Keys(snap.State.Stacks)) {
		r := snap.State.Stacks[n].LastRun
		if n == stack || r == nil {
			continue
		}
		if end := r.Started.Add(r.Duration); !end.Before(now.Add(-window)) && end.After(bestEnd) {
			best, bestEnd = During{Stack: n, Run: r.ID}, end
		}
	}
	return best
}

// emit sends an event of the monitor with the work of another stack that went on meanwhile. During an
// evaluation the event waits for release.
func (m *containerMonitor) emit(snap engine.Snapshot, ev MonitorEvent) {
	if ev.Outside == nil {
		ev.During = duringWork(snap, ev.Stack, ev.Time, m.Interval)
	}
	if m.holding {
		m.held = append(m.held, heldEvent{ev: ev})
		return
	}
	m.Hook(ev)
}
