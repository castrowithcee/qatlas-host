package compose

import (
	"context"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"
)

// Defaults the engine applies to a healthcheck field that is zero.
const (
	defaultHealthInterval = 30 * time.Second
	defaultHealthTimeout  = 30 * time.Second
	defaultHealthRetries  = 3
	// defaultStartInterval is the probe interval of the engine during a start period when none is set.
	defaultStartInterval = 5 * time.Second

	// runReserve is what the check leaves of the time left for the run, so the steps after it still fit.
	runReserve = 30 * time.Second
)

// Inspector reads the details of one container, with its healthcheck; *docker.Client implements it.
type Inspector interface {
	Inspect(ctx context.Context, ref string) (docker.Details, error)
}

// FirstProbeDelay is how long after the start of a container its healthcheck runs the first probe. The
// start interval applies only together with a start period; the engine's default of 5 seconds stands in when
// it is not set (an older engine probes at the interval, which healthDeadline still waits for).
func FirstProbeDelay(h *docker.HealthCheck) time.Duration {
	if h.StartPeriod > 0 {
		return orDefault(h.StartInterval, defaultStartInterval)
	}
	return orDefault(h.Interval, defaultHealthInterval)
}

// healthDeadline is when a container that still reports starting has a verdict at the latest: the first probe
// and its timeout, longer while the start period runs and while a failed probe leaves retries open.
func healthDeadline(d docker.Details) time.Time {
	h := d.HealthCheck
	interval, timeout := orDefault(h.Interval, defaultHealthInterval), orDefault(h.Timeout, defaultHealthTimeout)
	end := d.StartedAt.Add(FirstProbeDelay(h) + timeout)
	if h.StartPeriod > 0 {
		end = later(end, d.StartedAt.Add(h.StartPeriod+interval+timeout))
	}
	if n := len(h.Results); n > 0 && h.FailingStreak > 0 && h.FailingStreak < orRetries(h.Retries) && !h.Results[n-1].End.IsZero() {
		end = later(end, h.Results[n-1].End.Add(interval+timeout))
	}
	return end
}

func orRetries(n int) int {
	if n > 0 {
		return n
	}
	return defaultHealthRetries
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// probeLimit is what the wait for healthchecks has settled: the latest moment it may wait for, on the clock of
// the checker (the end of the run minus the reserve and the wait for readiness of the HTTP check, which stays
// free for it; capped is false when the run has no end), and the containers it has already named in the log.
type probeLimit struct {
	limit  time.Time
	capped bool
	logged map[string]bool
}

// newProbeLimit reads the end of the run once, when the check starts; ready is the time kept for the HTTP check.
func (k *Checker) newProbeLimit(ctx context.Context, ready time.Duration) *probeLimit {
	w := &probeLimit{logged: map[string]bool{}}
	if end, ok := ctx.Deadline(); ok {
		w.limit, w.capped = k.now().Add(time.Until(end)-runReserve-ready), true
	}
	return w
}

// waitForProbes raises deadline to what the healthchecks of the containers that still report starting need,
// never beyond the limit of the run. A first probe that falls after the limit ends the check at once. A
// container that cannot be inspected keeps the plain deadline.
func (k *Checker) waitForProbes(ctx context.Context, cs []Container, deadline time.Time, log Logger, w *probeLimit) (time.Time, error) {
	limit, capped := w.limit, w.capped
	for _, c := range cs {
		if c.Health != "starting" {
			continue
		}
		d, err := k.Inspect.Inspect(ctx, c.ID)
		if err != nil || d.HealthCheck == nil || d.StartedAt.IsZero() {
			continue
		}
		name := c.Service
		if name == "" {
			name = c.Name
		}
		first := d.StartedAt.Add(FirstProbeDelay(d.HealthCheck))
		if capped && first.After(limit) {
			return deadline, fmt.Errorf("container %s: its healthcheck runs the first probe %s after the start, later than the time left for this run; set healthcheck.start_interval or a shorter healthcheck.interval in the compose file",
				name, FirstProbeDelay(d.HealthCheck))
		}
		need := healthDeadline(d)
		if capped && need.After(limit) {
			need = limit
		}
		deadline = later(deadline, need)
		if !w.logged[c.ID] {
			w.logged[c.ID] = true
			log.Printf("container %s: waiting up to %s for its healthcheck", name, need.Sub(k.now()).Round(time.Second))
		}
	}
	return deadline, nil
}
