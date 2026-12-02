package compose

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"
)

type fakeInspector struct {
	h       *docker.HealthCheck
	started time.Time
	calls   int
}

func (f *fakeInspector) Inspect(context.Context, string) (docker.Details, error) {
	f.calls++
	return docker.Details{Container: docker.Container{StartedAt: f.started}, HealthCheck: f.h}, nil
}

const (
	startingPS = `{"ID":"c1","Service":"app","State":"running","Health":"starting"}` + "\n"
	healthyPS  = `{"ID":"c1","Service":"app","State":"running","Health":"healthy"}` + "\n"
)

// probeChecker returns a checker whose clock starts now and whose container reports starting for the given
// number of polls before it is healthy.
func probeChecker(polls int, h *docker.HealthCheck) (*Checker, *fakeClock, *fakeInspector, *fakeLog) {
	r := &fakeRunner{}
	for i := 0; i < polls; i++ {
		r.ps = append(r.ps, startingPS)
	}
	r.ps = append(r.ps, healthyPS)
	clk := &fakeClock{t: time.Now()}
	in := &fakeInspector{h: h, started: clk.t}
	k := &Checker{Exec: &Executor{Runner: r, Env: []string{"PATH=/bin"}}, Now: clk.Now, Sleep: clk.Sleep,
		Deadline: 2 * time.Minute, Interval: 2 * time.Second, Inspect: in}
	return k, clk, in, &fakeLog{}
}

func TestCheckWaitsForTheFirstProbeOfALongInterval(t *testing.T) {
	// The first probe is due after 5 minutes and answers after 150 polls of 2 seconds.
	k, clk, _, log := probeChecker(150, &docker.HealthCheck{Interval: 5 * time.Minute, Timeout: 30 * time.Second})
	if err := k.checkContainers(context.Background(), newStack(t, false), log); err != nil {
		t.Fatalf("check: %v\n%s", err, log.text())
	}
	if clk.sleeps != 150 || !strings.Contains(log.text(), "waiting up to 5m30s") {
		t.Errorf("sleeps = %d, log:\n%s", clk.sleeps, log.text())
	}
}

func TestCheckUsesTheStartIntervalOfAStartPeriod(t *testing.T) {
	h := &docker.HealthCheck{Interval: 5 * time.Minute, StartPeriod: time.Minute, StartInterval: 5 * time.Second}
	if got := FirstProbeDelay(h); got != 5*time.Second {
		t.Errorf("first probe delay = %s", got)
	}
	k, clk, _, log := probeChecker(3, h)
	if err := k.checkContainers(context.Background(), newStack(t, false), log); err != nil || clk.sleeps != 3 {
		t.Fatalf("check: %v, sleeps %d\n%s", err, clk.sleeps, log.text())
	}
}

func TestCheckKeepsTheDeadlineWithoutAHealthcheck(t *testing.T) {
	// Starting without a healthcheck to read, and a container without health at all, behave as before.
	k, _, in, log := probeChecker(1000, nil)
	err := k.checkContainers(context.Background(), newStack(t, false), log)
	if err == nil || !strings.Contains(err.Error(), "containers not ready in time") {
		t.Fatalf("check = %v", err)
	}
	k, clk, in2, log := probeChecker(0, nil)
	k.Exec.Runner.(*fakeRunner).ps = []string{`{"ID":"c1","Service":"app","State":"running"}` + "\n"}
	if err := k.checkContainers(context.Background(), newStack(t, false), log); err != nil || in2.calls != 0 || clk.sleeps != 0 {
		t.Errorf("check = %v, inspects %d, sleeps %d", err, in2.calls, clk.sleeps)
	}
	if in.calls == 0 {
		t.Error("the starting container was never inspected")
	}
}

func TestCheckEndsAtOnceWhenTheFirstProbeFallsAfterTheRunEnds(t *testing.T) {
	k, clk, _, log := probeChecker(150, &docker.HealthCheck{Interval: 5 * time.Minute})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	err := k.checkContainers(ctx, newStack(t, false), log)
	if err == nil || !strings.Contains(err.Error(), "healthcheck.start_interval") || !strings.Contains(err.Error(), "5m0s") || clk.sleeps != 0 {
		t.Fatalf("check = %v, sleeps %d", err, clk.sleeps)
	}
}

func TestCheckCapsTheWaitAtTheTimeLeft(t *testing.T) {
	// The first probe fits the run, but its timeout does not: the wait ends at the limit, not after it.
	k, clk, _, log := probeChecker(1000, &docker.HealthCheck{Interval: 3 * time.Minute, Timeout: 5 * time.Minute})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	begin := clk.t
	err := k.checkContainers(ctx, newStack(t, false), log)
	limit := 4*time.Minute - runReserve
	if elapsed := clk.t.Sub(begin); err == nil || !strings.Contains(err.Error(), "not ready in time") || elapsed < limit || elapsed > limit+3*time.Second {
		t.Fatalf("check = %v, waited %s, want about %s", err, elapsed, limit)
	}
}

func TestHealthDeadlineStaysWhileRetriesAreOpen(t *testing.T) {
	start := time.Now()
	h := &docker.HealthCheck{Interval: time.Minute, Timeout: 10 * time.Second, Retries: 3, FailingStreak: 1,
		Results: []docker.HealthResult{{End: start.Add(3 * time.Minute)}}}
	d := docker.Details{Container: docker.Container{StartedAt: start}, HealthCheck: h}
	if got, want := healthDeadline(d), start.Add(3*time.Minute+70*time.Second); !got.Equal(want) {
		t.Errorf("deadline = %s after start, want %s", got.Sub(start), want.Sub(start))
	}
	h.FailingStreak = 3
	if got := healthDeadline(d); !got.Equal(start.Add(70 * time.Second)) {
		t.Errorf("deadline without open retries = %s after start", got.Sub(start))
	}
}

func TestCheckProbesAtTheDefaultStartIntervalDuringAStartPeriod(t *testing.T) {
	h := &docker.HealthCheck{Interval: time.Hour, StartPeriod: 30 * time.Second}
	if got := FirstProbeDelay(h); got != 5*time.Second {
		t.Errorf("first probe delay = %s", got)
	}
	k, clk, _, log := probeChecker(3, h)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := k.checkContainers(ctx, newStack(t, false), log); err != nil || clk.sleeps != 3 {
		t.Fatalf("check: %v, sleeps %d\n%s", err, clk.sleeps, log.text())
	}
}
