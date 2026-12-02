package service

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const notReadyRun = "20260504T025500Z-00000001"

// readyRig is a monitor rig whose stack web has an HTTP check that answers as green says; probes counts the
// requests.
type readyRig struct {
	*monRig
	green  atomic.Bool
	probes atomic.Int32
	// onProbe runs inside a request.
	onProbe func()
}

func newReadyRig(t *testing.T) *readyRig {
	t.Helper()
	r := &readyRig{monRig: newMonRig(t)}
	r.eng.now = func() time.Time { return r.clock.now }
	r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
	r.mon.HTTPChecks = func() map[string]stacks.HTTPCheck {
		return map[string]stacks.HTTPCheck{"web": {URL: "http://web.example.invalid/health", Status: 200, ReadyWithin: time.Minute, RequestTimeout: 10 * time.Second}}
	}
	r.mon.Probe = func(context.Context, string, stacks.HTTPCheck) bool {
		r.probes.Add(1)
		if r.onProbe != nil {
			r.onProbe()
		}
		return r.green.Load()
	}
	return r
}

// notReadyUpdate leaves web as an update that ended not-ready does: not ready, under observation for an hour.
func (r *readyRig) notReadyUpdate() (until time.Time) {
	now := r.clock.now.UTC()
	st := r.eng.states["web"]
	st.LastRun = &engine.RunRecord{ID: notReadyRun, Stack: "web", Trigger: engine.TriggerUpdate, Result: engine.ResultNotReady, Started: now}
	st.Readiness = &engine.Readiness{Checked: now, Since: now}
	st.Observe = &engine.Observation{Run: notReadyRun, From: strings.Repeat("b", 40), Commit: st.Deployed,
		Backup: "20260504T025400Z-00000002", Since: now, Until: now.Add(time.Hour)}
	r.eng.states["web"] = st
	return st.Observe.Until
}

func (r *readyRig) readiness() *engine.Readiness { return r.eng.states["web"].Readiness }

func (r *readyRig) wantNoAction() {
	r.t.Helper()
	if len(r.eng.rollbacks) != 0 || len(r.eng.repairs) != 0 || r.eng.stackRestarts != 0 || len(r.dock.restarted) != 0 ||
		r.eng.states["web"].Failure != nil {
		r.t.Fatalf("rollbacks %v, repairs %+v, restarts %d/%v, failure %+v", r.eng.rollbacks, r.eng.repairs,
			r.eng.stackRestarts, r.dock.restarted, r.eng.states["web"].Failure)
	}
}

func TestMonitorReportsReadyOnceTheHTTPCheckPassesAfterANotReadyUpdate(t *testing.T) {
	r := newReadyRig(t)
	until := r.notReadyUpdate()
	since := r.readiness().Since
	for range 3 {
		r.poll(30 * time.Second)
	}
	if rd := r.readiness(); len(r.events) != 0 || rd.Ready || !rd.Since.Equal(since) || !rd.Checked.Equal(r.clock.now) || r.probes.Load() != 3 {
		t.Fatalf("while red: events %+v, readiness %+v, probes %d", r.events, rd, r.probes.Load())
	}
	r.green.Store(true)
	r.poll(30 * time.Second)
	if len(r.events) != 1 {
		t.Fatalf("events %+v", r.events)
	}
	ev := r.events[0]
	if ev.Kind != engine.FailureNotReady || !ev.Recovered || !ev.Since.Equal(since) || !ev.Time.Equal(r.clock.now) {
		t.Fatalf("ready event %+v", ev)
	}
	if rd := r.readiness(); !rd.Ready || !rd.Since.Equal(r.clock.now) {
		t.Fatalf("readiness %+v", rd)
	}
	r.pollUntil(until.Add(5 * time.Minute))
	if len(r.events) != 1 {
		t.Fatalf("events after the observation %+v", r.events)
	}
	r.wantNoAction()
}

func TestMonitorRollsBackAnUpdateStillNotReadyAtTheEndOfItsObservation(t *testing.T) {
	r := newReadyRig(t)
	until := r.notReadyUpdate()
	since := r.readiness().Since
	r.pollUntil(until.Add(-time.Second))
	if len(r.eng.rollbacks) != 0 || len(r.events) != 0 {
		t.Fatalf("before the end: rollbacks %v, events %+v", r.eng.rollbacks, r.events)
	}
	r.poll(30 * time.Second)
	if len(r.eng.rollbacks) != 1 || r.eng.failures[0].Kind != engine.FailureNotReady || !r.eng.failures[0].Since.Equal(since) {
		t.Fatalf("rollbacks %v, failures %+v", r.eng.rollbacks, r.eng.failures)
	}
	if !strings.Contains(r.logs.String(), "update rollback started") || len(r.events) != 0 || len(r.eng.repairs) != 0 {
		t.Fatalf("events %+v, log:\n%s", r.events, r.logs)
	}
	for range 5 {
		r.poll(30 * time.Second)
	}
	if len(r.eng.rollbacks) != 1 {
		t.Fatalf("rolled back again: %v", r.eng.rollbacks)
	}
}

func TestMonitorHaltsWhenTheUpdateNotReadyAtTheEndHasNoBackup(t *testing.T) {
	r := newReadyRig(t)
	until := r.notReadyUpdate()
	r.eng.rollbackErr = fmt.Errorf("%w: 20260504T025400Z-00000002", engine.ErrBackupMissing)
	r.pollUntil(until.Add(time.Minute))
	if len(r.events) != 1 {
		t.Fatalf("events %+v", r.events)
	}
	ev := r.events[0]
	if ev.Kind != engine.FailureNotReady || !ev.Halted || ev.Cause != notifier.CauseBackupMissing ||
		!strings.Contains(ev.Error, "backup of the update is missing") {
		t.Fatalf("halt event %+v", ev)
	}
	if rep := r.repair(); rep == nil || rep.Halted == nil {
		t.Fatalf("repair %+v", rep)
	}
	for range 10 {
		r.poll(30 * time.Second)
	}
	if len(r.events) != 1 || r.eng.stackRestarts != 0 || len(r.eng.repairs) != 0 {
		t.Fatalf("after the halt: events %+v, repairs %+v", r.events, r.eng.repairs)
	}
}

func TestMonitorOnlyReportsALossOfReadiness(t *testing.T) {
	for name, observe := range map[string]bool{"no observation": false, "lost after the observation": true} {
		t.Run(name, func(t *testing.T) {
			r := newReadyRig(t)
			if observe {
				r.notReadyUpdate()
				r.green.Store(true)
				r.pollUntil(r.clock.now.Add(2 * time.Hour))
				r.events = nil
			}
			r.green.Store(true)
			r.poll(30 * time.Second)
			if rd := r.readiness(); rd == nil || !rd.Ready || len(r.events) != 0 {
				t.Fatalf("green: readiness %+v, events %+v", rd, r.events)
			}
			r.green.Store(false)
			for range 20 {
				r.poll(30 * time.Second)
			}
			if len(r.events) != 1 || r.events[0].Kind != engine.FailureNotReady || r.events[0].Recovered || r.events[0].Halted {
				t.Fatalf("events %+v", r.events)
			}
			if rd := r.readiness(); rd.Ready || !rd.Since.Equal(r.events[0].Since) {
				t.Fatalf("readiness %+v", rd)
			}
			r.wantNoAction()
		})
	}
}

func TestMonitorChecksTheReadinessOnlyOfARunningStackWithAnHTTPCheck(t *testing.T) {
	for name, set := range map[string]func(r *readyRig){
		"no http check": func(r *readyRig) {
			r.mon.HTTPChecks = func() map[string]stacks.HTTPCheck { return nil }
		},
		"stopped": func(r *readyRig) {
			st := r.eng.states["web"]
			st.Stopped = &engine.Hold{Since: r.clock.now}
			r.eng.states["web"] = st
		},
		"run active":        func(r *readyRig) { r.eng.active["web"] = notReadyRun },
		"container failure": func(r *readyRig) { r.setApp("exited") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadyRig(t)
			r.green.Store(true)
			r.poll(30 * time.Second)
			r.probes.Store(0)
			r.green.Store(false)
			set(r)
			for range 10 {
				r.poll(30 * time.Second)
			}
			if r.probes.Load() != 0 {
				t.Fatalf("probes %d", r.probes.Load())
			}
			if name == "no http check" && r.readiness() != nil {
				t.Fatalf("readiness kept without a check: %+v", r.readiness())
			}
			for _, ev := range r.events {
				if ev.Kind == engine.FailureNotReady {
					t.Fatalf("readiness event %+v", ev)
				}
			}
		})
	}
}

func TestMonitorDropsAReadingWhenARunTakesTheStackDuringIt(t *testing.T) {
	r := newReadyRig(t)
	r.green.Store(true)
	r.poll(30 * time.Second)
	r.green.Store(false)
	r.onProbe = func() { r.eng.active["web"] = notReadyRun }
	r.poll(30 * time.Second)
	if rd := r.readiness(); len(r.events) != 0 || !rd.Ready {
		t.Fatalf("events %+v, readiness %+v", r.events, rd)
	}
}

func TestMonitorDropsAReadingWhenAnActionByHandRanDuringIt(t *testing.T) {
	r := newReadyRig(t)
	r.green.Store(true)
	r.poll(30 * time.Second)
	r.green.Store(false)
	// A restart through qhost took and freed the slot while the request ran.
	r.onProbe = func() { r.eng.claims["web"] += 2 }
	r.poll(30 * time.Second)
	if rd := r.readiness(); len(r.events) != 0 || !rd.Ready {
		t.Fatalf("events %+v, readiness %+v", r.events, rd)
	}
	r.onProbe = nil
	r.poll(30 * time.Second)
	if len(r.events) != 1 || r.events[0].Kind != engine.FailureNotReady {
		t.Fatalf("a loss after the action is reported as always: %+v", r.events)
	}
}
