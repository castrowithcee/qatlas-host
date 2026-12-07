package service_test

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// nextWindow lets the clock reach the next daily opening, which follows the one at since, and waits until its
// work is done.
func nextWindow(t *testing.T, h *harness, clock *svcClock, since time.Time) time.Time {
	t.Helper()
	at := since.Add(24 * time.Hour)
	// The scheduler never waits longer than an hour, so the clock moves on by the wait it has asked for.
	for clock.Now().Before(at) {
		step := min(time.Hour, at.Sub(clock.Now()))
		clock.awaitTimer(t, clock.Now().Add(step))
		clock.Advance(step)
	}
	for deadline := testwait.Deadline(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var res control.WindowResult
		if err := h.call(control.WindowShowCommand, nil, &res); err != nil {
			t.Fatal(err)
		}
		if res.LastRun.Equal(at) && !res.Running {
			return at
		}
		if time.Now().After(deadline) {
			t.Fatalf("the window of %s did not run: %+v", at, res)
		}
	}
}

func windowOfStack(t *testing.T, h *harness, name string) *control.WindowResultInfo {
	t.Helper()
	return stackStatus(t, h, name).Window
}

// requireWindow checks the stored window result of a stack: result, count and, for a skip, a reason and class.
func requireWindow(t *testing.T, h *harness, name, result string, count int, at time.Time) *control.WindowResultInfo {
	t.Helper()
	w := windowOfStack(t, h, name)
	if w == nil || w.Result != result || w.SkippedInRow != count || !w.At.Equal(at) {
		t.Fatalf("%s: window = %+v, want %s, count %d at %s", name, w, result, count, at)
	}
	return w
}

func TestWindowStoresTheResultOfEachStackAndCountsSkippedWindowsInARow(t *testing.T) {
	reg, dep := newRetryRegistry(t), &sequentialDeployer{}
	// The clock moves on by whole days; a git poll or monitor timer it fires would start a run of a stack that
	// meets the next window as an active run.
	h, clock := retryHarness(t, reg, dep, func(c *service.Config) { c.MonitorInterval, c.PollInterval = 30*24*time.Hour, 30*24*time.Hour })
	dep.reset(nil)
	// 404 is no transient failure, so the window does not ask again.
	failDemoApp(reg, http.StatusNotFound, "")

	startWindow(t, h, clock)
	awaitWindowDone(t, h)
	// plain-stack was updated, demo-stack's registry check failed
	requireWindow(t, h, "plain-stack", engine.WindowUpdated, 0, windowStart)
	w := requireWindow(t, h, "demo-stack", engine.WindowSkipped, 1, windowStart)
	if w.Reason == "" || w.Class == "" {
		t.Fatalf("the skip has no reason or class: %+v", w)
	}
	if u := storedUpdates(t, h, "demo-stack"); u.Window == nil || *u.Window != *w {
		t.Fatalf("the update list shows %+v, the status %+v", u.Window, w)
	}

	at := nextWindow(t, h, clock, windowStart)
	// plain-stack is current now: nothing to do, and the reason stays empty
	if p := requireWindow(t, h, "plain-stack", engine.WindowNothingToDo, 0, at); p.Reason != "" {
		t.Fatalf("plain-stack has a reason: %+v", p)
	}
	requireWindow(t, h, "demo-stack", engine.WindowSkipped, 2, at)

	reg.setStatus(0)
	at = nextWindow(t, h, clock, at)
	if d := requireWindow(t, h, "demo-stack", engine.WindowUpdated, 0, at); d.Reason != "" || d.Class != "" {
		t.Fatalf("demo-stack keeps a reason after the success: %+v", d)
	}
}

func TestWindowGivesNoResultToAPausedOrManualStack(t *testing.T) {
	dep := &sequentialDeployer{}
	h, clock, _ := windowHarness(t, dep, map[string]string{
		servicetest.Settings("plain-stack"): manualRules,
	})
	if err := h.call(control.PauseCommand, control.HoldArgs{Stack: "demo-stack"}, nil); err != nil {
		t.Fatal(err)
	}
	openWindow(t, h, clock)
	for _, name := range []string{"demo-stack", "plain-stack"} {
		if w := windowOfStack(t, h, name); w != nil {
			t.Errorf("%s has the window result %+v", name, w)
		}
	}
}

func TestWindowDefersAStackThatItsClosingLeftUnserved(t *testing.T) {
	dep := &sequentialDeployer{}
	majorRules := "version: 1\nupdate:\n  mode: automatic\n  ceiling: major\n"
	h, clock, _ := windowHarness(t, dep, map[string]string{servicetest.Settings("demo-stack"): majorRules, servicetest.Settings("plain-stack"): automaticRules})
	var once sync.Once
	dep.reset(func(stack string) {
		if stack == "demo-stack" {
			once.Do(func() { clock.Advance(2 * time.Hour) })
		}
	})
	openWindow(t, h, clock)
	if w := windowOfStack(t, h, "demo-stack"); w == nil || w.Result != engine.WindowUpdated {
		t.Fatalf("demo-stack = %+v", w)
	}
	if w := windowOfStack(t, h, "plain-stack"); w == nil || w.Result != engine.WindowDeferred || w.Reason == "" || w.SkippedInRow != 0 {
		t.Fatalf("plain-stack = %+v", w)
	}
}
