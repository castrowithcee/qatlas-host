package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// healthLines describes the health check of a container for 'container show': its definition and its last
// run. Command and output are as the service sent them, masked or left out.
func healthLines(h *control.ContainerHealthCheck) (check, last string) {
	if h == nil {
		return "no health check", ""
	}
	var parts []string
	if len(h.Test) > 0 {
		parts = append(parts, strings.Join(h.Test, " "))
	}
	for _, p := range []struct {
		name string
		secs int64
	}{{"interval", h.IntervalSecs}, {"timeout", h.TimeoutSecs}, {"start period", h.StartPeriodSecs}} {
		if p.secs > 0 {
			parts = append(parts, fmt.Sprintf("%s %ds", p.name, p.secs))
		}
	}
	if h.Retries > 0 {
		parts = append(parts, fmt.Sprintf("retries %d", h.Retries))
	}
	parts = append(parts, fmt.Sprintf("failing streak %d", h.FailingStreak))
	check = strings.Join(parts, "; ")
	if len(h.Results) == 0 {
		return check, "not run yet"
	}
	r := h.Results[len(h.Results)-1]
	last = fmt.Sprintf("%s exit %d", r.Start.UTC().Format(time.RFC3339), r.ExitCode)
	if r.Output != "" {
		last += ": " + r.Output
		if r.Truncated {
			last += " (truncated)"
		}
	}
	return check, last
}
