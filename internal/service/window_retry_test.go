package service_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// windowStart is when the retry tests' window opens; it lasts an hour.
var windowStart = noon.Add(30 * time.Minute)

// retryHarness has two stacks in automatic mode with different repositories: demo-stack on demo/app, which the
// registry limits in these tests, and plain-stack on demo/other, which it never limits.
func retryHarness(t *testing.T, reg *fakeRegistry, dep *sequentialDeployer, opts ...func(*service.Config)) (*harness, *svcClock) {
	t.Helper()
	clock := &svcClock{now: noon}
	quiet := func(c *service.Config) { c.MonitorInterval, c.PollInterval = 24*time.Hour, 24*time.Hour }
	files := map[string]string{
		servicetest.Settings("demo-stack"):  automaticRules,
		servicetest.Settings("plain-stack"): automaticRules,
		"plain-stack/compose.yaml":          "services:\n  app:\n    image: registry.example.test/demo/other:${DEMO_APP_VERSION}\n",
	}
	h := boundWith(t, dep, files, append([]func(*service.Config){withRegistry(reg.URL), withClock(clock, nil), quiet}, opts...)...)
	return h, clock
}

// startWindow opens the window and returns without waiting for the work, which may wait for a repeat.
func startWindow(t *testing.T, h *harness, clock *svcClock) {
	t.Helper()
	if err := h.call(control.WindowSetCommand, control.WindowSetArgs{Start: "12:30", Duration: "1h"}, nil); err != nil {
		t.Fatal(err)
	}
	clock.awaitTimer(t, windowStart)
	clock.Advance(30 * time.Minute)
}

// awaitWindowDone waits until the window's work has ended.
func awaitWindowDone(t *testing.T, h *harness) {
	t.Helper()
	for deadline := testwait.Deadline(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var res control.WindowResult
		if err := h.call(control.WindowShowCommand, nil, &res); err != nil {
			t.Fatal(err)
		}
		if !res.LastRun.IsZero() && !res.Running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the window work did not end: %+v", res)
		}
	}
}

func limitDemoApp(reg *fakeRegistry, retryAfter string) {
	failDemoApp(reg, http.StatusTooManyRequests, retryAfter)
}

// failDemoApp makes the registry answer every request for demo/app with status.
func failDemoApp(reg *fakeRegistry, status int, retryAfter string) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.status, reg.only, reg.retryAfter = status, "demo/app", retryAfter
}

func newRetryRegistry(t *testing.T) *fakeRegistry {
	return newFakeRegistry(t, "0.9.1", "0.9.2", "1.2.3", "1.3.0", "2.0.0", "2.1.0-rc.1")
}

func TestWindowAsksAThrottledStackAgainAfterTheOthersAndUpdatesIt(t *testing.T) {
	reg, dep := newRetryRegistry(t), &sequentialDeployer{}
	h, clock := retryHarness(t, reg, dep)
	dep.reset(nil)
	limitDemoApp(reg, "")

	startWindow(t, h, clock)
	clock.awaitTimer(t, windowStart.Add(time.Minute)) // the others are done before the wait begins
	if pulls, _ := dep.pulled(); !slices.Equal(pulls, []string{"plain-stack"}) {
		t.Fatalf("pulls before the repeat = %v", pulls)
	}
	if s := storedUpdates(t, h, "demo-stack"); s.Items[0].Status != "error" {
		t.Fatalf("the stored result of the limited stack = %+v", s)
	}
	reg.setStatus(0)
	clock.Advance(time.Minute)
	awaitWindowDone(t, h)

	if pulls, _ := dep.pulled(); !slices.Equal(pulls, []string{"plain-stack", "demo-stack"}) {
		t.Fatalf("pulls = %v", pulls)
	}
	want := []string{"Update plain-stack DEMO_APP_VERSION from 0.9.1 to 0.9.2", "Update demo-stack DEMO_APP_VERSION from 1.2.3 to 1.3.0"}
	if got := h.git.Pushed(); !slices.Equal(got, want) {
		t.Fatalf("pushed = %q", got)
	}
	if s := storedUpdates(t, h, "demo-stack"); s.Items[0].Current != "1.3.0" || s.Items[0].Status != "current" {
		t.Fatalf("demo-stack updates = %+v", s)
	}
}

func TestWindowRepeatWaitsDoubleUpToFifteenMinutesAndNeverPastTheWindow(t *testing.T) {
	reg, dep := newRetryRegistry(t), &sequentialDeployer{}
	h, clock := retryHarness(t, reg, dep)
	limitDemoApp(reg, "")
	startWindow(t, h, clock)

	at := windowStart
	for _, wait := range []time.Duration{1, 2, 4, 8, 15, 15} {
		wait *= time.Minute
		clock.awaitTimer(t, at.Add(wait))
		clock.Advance(wait)
		at = at.Add(wait)
	}
	// 13:15: the next wait of 15 minutes would end at the close of the window, so the work ends
	awaitWindowDone(t, h)
	if !strings.Contains(h.logs.String(), "would fall after the window") {
		t.Fatalf("no log line about the end: %s", h.logs.String())
	}
	asked := reg.listCount()
	clock.Advance(time.Hour)
	time.Sleep(50 * time.Millisecond)
	if got := reg.listCount(); got != asked {
		t.Fatalf("asked %d times after the work ended", got-asked)
	}
	if s := storedUpdates(t, h, "demo-stack"); s.Items[0].Status != "error" {
		t.Fatalf("the stored error is gone: %+v", s)
	}
}

func TestWindowRepeatFollowsALongerRetryAfterAndDropsOneBeyondTheWindow(t *testing.T) {
	reg, dep := newRetryRegistry(t), &sequentialDeployer{}
	h, clock := retryHarness(t, reg, dep)
	dep.reset(nil)
	limitDemoApp(reg, "600")
	startWindow(t, h, clock)
	clock.awaitTimer(t, windowStart.Add(10*time.Minute)) // longer than the first wait of a minute
	limitDemoApp(reg, "7200")
	clock.Advance(10 * time.Minute)
	awaitWindowDone(t, h) // two hours reach past the end, so there is no further timer
	if pulls, _ := dep.pulled(); slices.Contains(pulls, "demo-stack") {
		t.Fatalf("pulls = %v", pulls)
	}
}

func TestWindowRepeatDoesNotUpdateAfterANotReadyRun(t *testing.T) {
	reg, dep := newRetryRegistry(t), &sequentialDeployer{}
	h, clock := retryHarness(t, reg, dep)
	dep.reset(nil)
	dep.mu.Lock()
	dep.notReady = true
	dep.mu.Unlock()
	limitDemoApp(reg, "")
	startWindow(t, h, clock)
	clock.awaitTimer(t, windowStart.Add(time.Minute))
	reg.setStatus(0)
	clock.Advance(time.Minute)
	awaitWindowDone(t, h)

	if pulls, _ := dep.pulled(); !slices.Equal(pulls, []string{"plain-stack"}) {
		t.Fatalf("pulls = %v", pulls)
	}
	// the repeat stored its answer: the update is visible, not applied
	if s := storedUpdates(t, h, "demo-stack"); s.Items[0].Status != "update" {
		t.Fatalf("demo-stack updates = %+v", s)
	}
}

func TestWindowAsksAgainAfterAServerErrorAndUpdatesInTheSameWindow(t *testing.T) {
	reg, dep := newRetryRegistry(t), &sequentialDeployer{}
	h, clock := retryHarness(t, reg, dep)
	dep.reset(nil)
	failDemoApp(reg, http.StatusInternalServerError, "")

	startWindow(t, h, clock)
	clock.awaitTimer(t, windowStart.Add(time.Minute))
	reg.setStatus(0)
	clock.Advance(time.Minute)
	awaitWindowDone(t, h)

	if pulls, _ := dep.pulled(); !slices.Equal(pulls, []string{"plain-stack", "demo-stack"}) {
		t.Fatalf("pulls = %v", pulls)
	}
	if s := storedUpdates(t, h, "demo-stack"); s.Items[0].Current != "1.3.0" || s.Items[0].Status != "current" {
		t.Fatalf("demo-stack updates = %+v", s)
	}
}

func TestWindowDoesNotAskAgainAfterAnAnswerThatCannotPass(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		reg, dep := newRetryRegistry(t), &sequentialDeployer{}
		h, clock := retryHarness(t, reg, dep)
		failDemoApp(reg, status, "")
		startWindow(t, h, clock)
		awaitWindowDone(t, h)
		asked := reg.listCount()
		clock.Advance(time.Hour)
		time.Sleep(50 * time.Millisecond)
		if got := reg.listCount(); got != asked {
			t.Fatalf("status %d: asked %d times after the first check", status, got-asked)
		}
		if strings.Contains(h.logs.String(), "asking again") {
			t.Fatalf("status %d: the window asked again: %s", status, h.logs.String())
		}
	}
}

func TestWindowAsksAgainForTheStacksTheCheckTimeoutCutOff(t *testing.T) {
	reg, dep := newRetryRegistry(t), &sequentialDeployer{}
	h, clock := retryHarness(t, reg, dep)
	dep.reset(nil)
	restore := service.SetWindowCheckTimeout(time.Nanosecond) // the whole check runs into its timeout
	t.Cleanup(restore)
	startWindow(t, h, clock)
	clock.awaitTimer(t, windowStart.Add(time.Minute))
	if pulls, _ := dep.pulled(); len(pulls) != 0 {
		t.Fatalf("pulls before the repeat = %v", pulls)
	}
	restore()
	clock.Advance(time.Minute)
	awaitWindowDone(t, h)

	if pulls, _ := dep.pulled(); !slices.Equal(pulls, []string{"demo-stack", "plain-stack"}) {
		t.Fatalf("pulls = %v", pulls)
	}
}
