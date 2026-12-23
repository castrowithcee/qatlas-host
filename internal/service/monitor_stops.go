package service

import (
	"maps"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

const (
	// outsideGrace is how long a stack must be left alone after the last stop or removal before it counts as stopped
	// outside qhost: a container that is recreated or restarted by another tool runs again by then.
	outsideGrace = 30 * time.Second
	// stoppingMax is how long a signal may be the begin of a stop that is still going on.
	stoppingMax = 2 * time.Minute
	// ownSettle is how late after its work Docker may still report an end without a signal that qhost caused.
	ownSettle = 2 * time.Second
	// stopMemory bounds how long the events of a container are kept without a new one.
	stopMemory     = 15 * time.Minute
	maxStopSignals = 8
)

// stopRecord is what the event stream said about the end of one container since it last started. Docker reports kill,
// die and stop for a stop and destroy for a removal, in no fixed order; for a crash it reports only die.
type stopRecord struct {
	stack string
	// signals are the times of kill, stop and destroy, died is the last end of the container and last the latest event.
	signals    []time.Time
	died, last time.Time
	// killed says a kill was seen, ended that a stop or destroy was: only then the end was wanted.
	killed, ended bool
}

// takeStop records an event for the stops outside qhost. The caller holds the lock.
func (e *monitorEvents) takeStop(ev docker.Event, now time.Time) {
	at := ev.Time
	if at.After(now) {
		at = now
	}
	r, known := e.stops[ev.ActorID]
	switch ev.Action {
	case "start":
		delete(e.stops, ev.ActorID)
		maps.DeleteFunc(e.started, func(_ string, t time.Time) bool { return now.Sub(t) > stopMemory })
		if e.started == nil {
			e.started = map[string]time.Time{}
		}
		if len(e.started) < maxOOMRecords {
			e.started[ev.ActorID] = at
		}
		return
	case "die":
		if !known {
			return
		}
		r.died = at
	case "kill", "stop", "destroy":
		r.signals = append(slices.Clone(r.signals[max(len(r.signals)-maxStopSignals+1, 0):]), at)
		r.killed = r.killed || ev.Action == "kill"
		r.ended = r.ended || ev.Action != "kill"
	default:
		return
	}
	r.stack, r.last = ev.Attributes[projectLabel], at
	maps.DeleteFunc(e.stops, func(_ string, r stopRecord) bool { return now.Sub(r.last) > stopMemory })
	if e.stops == nil {
		e.stops = map[string]stopRecord{}
	}
	if known || len(e.stops) < maxOOMRecords {
		e.stops[ev.ActorID] = r
	}
}

// streamOpened tells that the events come in from now on. What was open from the stream before is dropped: Docker
// keeps its events in memory and sends them again from resumeFrom on, unless it ended meanwhile. Its stops then were
// those of its own end.
func (e *monitorEvents) streamOpened(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.opened.IsZero() {
		e.opened = now
	}
	e.lost = time.Time{}
	e.stops = nil
}

func (e *monitorEvents) streamLost(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lost.IsZero() {
		e.lost = now
	}
}

// resumeFrom is the time to open the stream from: since, or the first event of the stops that are still open.
func (e *monitorEvents) resumeFrom(since time.Time) time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.stops {
		if len(r.signals) > 0 && r.signals[0].Before(since) {
			since = r.signals[0]
		}
	}
	return since
}

// stopView is what a reading sees of the events of one stack.
type stopView struct {
	records map[string]stopRecord
	started map[string]time.Time
	// live says the stream that brought the records is still open. Without it Docker itself may have ended.
	live bool
}

// stopsOf returns the stops of the stack that are not the work of qhost, as snap knows it. A stop whose begin came
// before the first stream was open may be one that qhost asked for before it was restarted, so it is left out.
func (e *monitorEvents) stopsOf(stack string, snap engine.Snapshot, now time.Time) stopView {
	e.mu.Lock()
	defer e.mu.Unlock()
	v := stopView{records: map[string]stopRecord{}, started: maps.Clone(e.started), live: e.lost.IsZero()}
	if !v.live && now.Sub(e.lost) > eventRetryMax {
		return v
	}
	for id, r := range e.stops {
		if r.stack == stack && !r.own(snap) && (r.killed || r.last.Sub(e.opened) > stoppingMax) {
			v.records[id] = r
		}
	}
	return v
}

// open tells whether one of the stops is wanted or still going on.
func (v stopView) open(now time.Time) bool {
	for _, r := range v.records {
		if r.ended || r.pending(now) {
			return true
		}
	}
	return false
}

// own tells whether the stop is the work of qhost: it began while qhost worked on the stack. An end without a signal,
// such as the removal of a container that was off already, may be reported a moment after that work.
func (r stopRecord) own(snap engine.Snapshot) bool {
	return len(r.signals) > 0 && snap.WorkedAt(r.stack, r.signals[0], 0) ||
		!r.killed && slices.ContainsFunc(r.signals, func(at time.Time) bool { return snap.WorkedAt(r.stack, at, ownSettle) })
}

// pending tells whether the stop is still going on: the container got a signal and has not ended yet, or it ended a
// moment ago and Docker has not said whether that was the stop.
func (r stopRecord) pending(now time.Time) bool {
	switch {
	case r.ended:
		return false
	case r.died.IsZero():
		return now.Sub(r.last) < stoppingMax
	}
	return now.Sub(r.died) < eventSettle
}

// forgetStop drops the record of the container.
func (e *monitorEvents) forgetStop(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.stops, id)
}

// settleStop drops the record of a stop that came to nothing: the container runs or was replaced. A later crash must
// not be taken for that stop.
func (e *monitorEvents) settleStop(id string, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r := e.stops[id]; r.ended && now.Sub(r.last) >= outsideGrace {
		delete(e.stops, id)
	}
}

// has tells whether the events have a record of the container.
func (e *monitorEvents) has(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.stops[id]
	return ok
}
