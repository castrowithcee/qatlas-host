package service

import (
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// healthDetail maps a health check to the answer. Command and output are text of the container that can hold
// secrets: reveal gives them with control characters masked, an own stack's are redacted too, and those of
// every other kind are left out. State, times and exit codes always stay.
func (s *containerService) healthDetail(h *docker.HealthCheck, kind, project string, reveal bool) *control.ContainerHealthCheck {
	if h == nil {
		return nil
	}
	secs := func(d time.Duration) int64 { return int64(d / time.Second) }
	show := reveal || kind == control.ContainerKindOwn
	text := s.freeText(kind, project)
	if reveal {
		text = maskControl
	}
	out := &control.ContainerHealthCheck{
		IntervalSecs: secs(h.Interval), TimeoutSecs: secs(h.Timeout), StartPeriodSecs: secs(h.StartPeriod),
		Retries: h.Retries, FailingStreak: h.FailingStreak, Results: []control.ContainerHealthResult{},
	}
	if show {
		for _, t := range h.Test {
			out.Test = append(out.Test, text(t))
		}
	}
	for _, r := range h.Results {
		res := control.ContainerHealthResult{Start: r.Start, End: r.End, ExitCode: r.ExitCode, Truncated: r.Truncated}
		if show {
			res.Output = text(r.Output)
		}
		out.Results = append(out.Results, res)
	}
	return out
}
