package service_test

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// listDocker lists the single container held in details, as the engine would show it after the actions, and
// counts the readings of the failure monitor.
type listDocker struct {
	*fakeDocker
	readings *atomic.Int32
}

func (l listDocker) List(_ context.Context) ([]docker.Container, error) {
	if calledFromMonitorStep() {
		l.readings.Add(1)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return []docker.Container{l.details["c1"].Container}, nil
}

// calledFromMonitorStep tells a reading of the failure monitor from the other callers of List, such as the
// metrics sampler and the container actions, which run on their own schedule.
func calledFromMonitorStep() bool {
	pc := make([]uintptr, 16)
	frames := runtime.CallersFrames(pc[:runtime.Callers(2, pc)])
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.Function, ".(*containerMonitor).step") {
			return true
		}
		if !more {
			return false
		}
	}
}

// awaitFullReading returns once the monitor has evaluated a reading taken after the call and sent its events:
// readings never overlap, so the reading after the next one starts only when that one is done.
func awaitFullReading(t *testing.T, readings *atomic.Int32) {
	t.Helper()
	from := readings.Load()
	testwait.Until(t, 5*time.Second, "two more readings of the monitor", func() bool { return readings.Load() >= from+2 })
}

// failedInStatus reports whether the status shows a failed container of the stack.
func failedInStatus(t *testing.T, h *harness, stack string) bool {
	t.Helper()
	var st control.StatusResult
	if err := h.call(control.StatusCommand, nil, &st); err != nil {
		t.Fatal(err)
	}
	for _, s := range st.Engine.Stacks {
		for _, f := range s.Findings {
			if s.Name == stack && f.Kind == "container-failed" {
				return true
			}
		}
	}
	return false
}

func TestMonitorInServiceQhostStopIsNoFailureButAnExitIs(t *testing.T) {
	fd := &fakeDocker{details: map[string]docker.Details{}}
	readings := &atomic.Int32{}
	var mu sync.Mutex
	var events []service.MonitorEvent
	eventCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(events)
	}
	h := boundWith(t, &fakeDeployer{}, nil, withDocker(listDocker{fd, readings}), func(c *service.Config) {
		c.MonitorInterval = 10 * time.Millisecond
		c.OnMonitorEvent = func(ev service.MonitorEvent) {
			mu.Lock()
			defer mu.Unlock()
			// The fake engine shows no container until the test adds one; those "missing" events are not under test.
			if ev.Kind != "missing" {
				events = append(events, ev)
			}
		}
	})
	labels := map[string]string{lblProject: "plain-stack", lblDir: filepath.Join(h.dir, "plain-stack"), "com.docker.compose.service": "app"}
	c := running("c1", "plain-stack-app-1", labels)
	fd.mu.Lock()
	fd.details["plain-stack-app-1"], fd.details["c1"] = docker.Details{Container: c}, docker.Details{Container: c}
	fd.mu.Unlock()

	if err := h.call(control.ContainerStopCommand, control.ContainerActionArgs{Name: "plain-stack-app-1"}, nil); err != nil {
		t.Fatal(err)
	}
	awaitFullReading(t, readings)
	if n := eventCount(); n != 0 {
		t.Fatalf("a stop through qhost was reported: %d events", n)
	}

	// started and then exited on its own: one failure, shown in the status
	if err := h.call(control.ContainerStartCommand, control.ContainerActionArgs{Name: "plain-stack-app-1"}, nil); err != nil {
		t.Fatal(err)
	}
	// The monitor must see the container running, which ends the marker of the stop, before it exits.
	awaitFullReading(t, readings)
	fd.setStateLocked("exited")
	testwait.Until(t, 5*time.Second, "the finding in the status", func() bool { return failedInStatus(t, h, "plain-stack") })
	testwait.Until(t, 5*time.Second, "the failure event", func() bool { return eventCount() > 0 })
	// A second event would come from a later reading.
	awaitFullReading(t, readings)
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 1 || events[0].Stack != "plain-stack" || events[0].Kind != "exited" || events[0].Recovered {
		t.Fatalf("events = %+v", events)
	}
}

func (f *fakeDocker) setStateLocked(state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setState(state)("c1")
}
