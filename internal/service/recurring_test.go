package service

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// bundleRig is a monitor rig whose events pass a bundler; events keeps what is sent.
type bundleRig struct {
	*monRig
	reports []recurringFailure
	ready   bool
}

func newBundleRig(t *testing.T) *bundleRig {
	r := &bundleRig{monRig: newMonRig(t), ready: true}
	r.withHistory()
	r.arm()
	r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
	r.poll(30 * time.Second)
	return r
}

// arm gives the monitor a new bundler, as a start of the service does.
func (r *bundleRig) arm() {
	b := newFailureBundler(r.mon.History, func(ev MonitorEvent) { r.events = append(r.events, ev) },
		func(f recurringFailure) { r.reports = append(r.reports, f) }, r.mon.Log)
	r.mon.Bundler, r.mon.Hook = b, b.event
}

func (r *bundleRig) set(id, state string) {
	for i := range r.dock.list {
		if r.dock.list[i].ID == id {
			r.dock.list[i].State = state
		}
	}
}

// outage is fail, and an hour later the restarts are forgotten.
func (r *bundleRig) outage(at time.Time, id string) {
	r.t.Helper()
	r.fail(at, id)
	r.poll(time.Hour)
}

// fail lets the container id fail at at and run again after two minutes.
func (r *bundleRig) fail(at time.Time, id string) {
	r.t.Helper()
	r.clock.now = at.Add(-30 * time.Second)
	r.set(id, "exited")
	r.poll(30 * time.Second)
	r.poll(time.Minute)
	r.set(id, "running")
	r.poll(30 * time.Second)
	r.poll(30 * time.Second)
}

func night(day int) time.Time { return time.Date(2026, 6, day, 3, 0, 0, 0, time.UTC) }

// pattern makes three outages of the app container, on the first three nights.
func (r *bundleRig) pattern() {
	r.t.Helper()
	for d := 1; d <= 3; d++ {
		r.outage(night(d), "1")
	}
	r.wantEvents(2, 2)
	if len(r.reports) != 1 || len(r.reports[0].failures) != 3 || r.reports[0].summary || r.reports[0].Name != "web-app-1" {
		r.t.Fatalf("reports = %+v", r.reports)
	}
}

func TestRecurringFailureReplacesTheSingleOnesUntilAWeekWithoutOne(t *testing.T) {
	r := newBundleRig(t)
	r.pattern()
	r.outage(night(4), "1")
	r.outage(night(5).Add(11*time.Hour), "1")
	r.arm() // also after a start of the service
	r.outage(night(6), "1")
	r.wantEvents(2, 2)
	st := withRecurring(context.Background(), r.mon.History, r.clock.now, control.EngineStatus{Stacks: []control.StackStatus{{Name: "db"}, {Name: "web"}}})
	if len(st.Stacks[0].Recurring) != 0 || len(st.Stacks[1].Recurring) != 1 || len(st.Stacks[1].Recurring[0].Failures) != 6 {
		t.Fatalf("status = %+v", st.Stacks)
	}

	r.clock.now = night(10)
	r.poll(time.Minute)
	if len(r.reports) != 2 || !r.reports[1].summary || len(r.reports[1].failures) != 3 {
		t.Fatalf("reports = %+v", r.reports)
	}
	if f := r.reports[1]; !f.SameTime(f.failures[0]) || f.SameTime(f.failures[1]) {
		t.Fatalf("the failure at another time is not told apart: %+v", f)
	}

	r.clock.now = night(13)
	r.poll(time.Minute) // a week after the last failure
	r.outage(night(14), "1")
	r.wantEvents(3, 3)
	if len(r.reports) != 2 {
		t.Fatalf("reports = %+v", r.reports)
	}
}

func TestFailuresAtScatteredTimesAreReportedOneByOne(t *testing.T) {
	r := newBundleRig(t)
	for d := 1; d <= 5; d++ {
		r.outage(night(d).Add(time.Duration(d)*time.Hour), "1")
	}
	r.wantEvents(5, 5)
	if len(r.reports) != 0 {
		t.Fatalf("reports = %+v", r.reports)
	}
}

func TestARepairThatDoesNotHelpIsReportedAtOnceDespiteAPattern(t *testing.T) {
	r := newBundleRig(t)
	r.pattern()
	r.clock.now = night(4)
	r.set("1", "exited")
	r.pollUntil(night(4).Add(23 * time.Minute))
	r.wantEvents(2, 2)
	if r.halts() != 1 {
		t.Fatalf("halts = %d: %+v", r.halts(), r.events)
	}
	// Whoever was told that the repair failed is told that the container runs again, also after a start of the service.
	r.arm()
	r.set("1", "running")
	r.poll(30 * time.Second)
	r.poll(30 * time.Second)
	r.wantEvents(2, 3)
	// The repair stays halted, so the next failure is not kept back.
	r.outage(night(5), "1")
	r.wantEvents(3, 4)
}

func TestAnotherContainerOfTheStackIsReportedDespiteAPattern(t *testing.T) {
	r := newBundleRig(t)
	r.pattern()
	r.outage(night(4).Add(9*time.Hour), "2")
	r.wantEvents(3, 3)

	// It fails while the failure that is kept back is still open.
	r.clock.now = night(5)
	r.set("1", "exited")
	r.poll(30 * time.Second)
	r.wantEvents(3, 3)
	r.set("2", "exited")
	r.poll(30 * time.Second)
	r.wantEvents(4, 3)
	if ev := r.events[len(r.events)-1]; ev.Container != "web-db-1" {
		t.Fatalf("event = %+v", ev)
	}
	r.set("1", "running")
	r.set("2", "running")
	r.poll(30 * time.Second)
	r.poll(30 * time.Second)
	r.wantEvents(4, 4)
}

// readiness gives the stack an HTTP check that answers with r.ready.
func (r *bundleRig) readiness() {
	r.mon.HTTPChecks = func() map[string]stacks.HTTPCheck { return map[string]stacks.HTTPCheck{"web": {}} }
	r.mon.Probe = func(context.Context, string, stacks.HTTPCheck) bool { return r.ready }
}

func TestAStackThatStaysNotReadyIsReportedAfterFifteenMinutesDespiteAPattern(t *testing.T) {
	r := newBundleRig(t)
	r.pattern()
	r.readiness()
	// Not ready for a moment after the failure: nothing is sent.
	r.ready = false
	r.fail(night(4), "1")
	r.poll(30 * time.Second)
	r.ready = true
	r.poll(30 * time.Second)
	r.wantEvents(2, 2)

	r.ready = false
	r.fail(night(5), "1")
	start := r.clock.now
	r.pollUntil(start.Add(14 * time.Minute))
	r.wantEvents(2, 2)
	r.pollUntil(start.Add(17 * time.Minute))
	r.wantEvents(3, 2)
	if ev := r.events[len(r.events)-1]; ev.Kind != engine.FailureNotReady {
		t.Fatalf("event = %+v", ev)
	}
	r.ready = true
	r.poll(30 * time.Second)
	r.wantEvents(3, 3)

	// Without a failure of the container both are sent, though late.
	r.clock.now = night(5).Add(8 * time.Hour)
	r.ready = false
	r.poll(30 * time.Second)
	r.ready = true
	r.poll(30 * time.Second)
	r.wantEvents(4, 4)

	// The end of the service sends what is held back.
	r.ready = false
	r.poll(30 * time.Second)
	r.wantEvents(4, 4)
	r.mon.Bundler.drain()
	r.wantEvents(5, 4)
}
