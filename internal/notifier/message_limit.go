package notifier

import (
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
)

// EventResourceLimitNear is a resource of a container, memory, processes or CPU, that stayed near its limit, or that
// the limit of the processes refused. It comes from the deploy service, once for each container, resource and limit
// while the situation lasts, and is collected with the other events.
const EventResourceLimitNear = "resource-limit-near"

// LimitInfo describes a container near a limit. Peak, Limit and Suggested are in the unit of the resource: bytes
// of memory, a number of processes, percent of one core for the CPU. Percent is Peak in percent of Limit, Refused
// the processes the limit refused, Compose the line of the compose file that sets the suggested limit, Last the
// last time the container was near the limit.
type LimitInfo struct {
	Peak        float64 `json:"peak"`
	Limit       float64 `json:"limit"`
	Percent     float64 `json:"percent"`
	Refused     int64   `json:"refused,omitempty"`
	Suggested   float64 `json:"suggested"`
	Compose     string  `json:"compose"`
	Preliminary bool    `json:"preliminary,omitempty"`
	Last        string  `json:"last,omitempty"`
}

// limitMessage writes the notification of a resource-limit-near event in plain words.
func limitMessage(ev Event) (string, []string) {
	subject := "Stack " + ev.Stack + ": container " + ev.Container + " is near its " + ev.Resource + " limit"
	l := ev.Limit
	if l == nil {
		return subject, nil
	}
	res := containermetrics.Resource(ev.Resource)
	text := []string{fmt.Sprintf("Container %s of stack %s used up to %s, %.0f%% of its %s limit of %s.",
		ev.Container, ev.Stack, containermetrics.Format(res, l.Peak), l.Percent, ev.Resource, containermetrics.Format(res, l.Limit))}
	if l.Refused > 0 {
		text = append(text, fmt.Sprintf("The limit refused %d new processes, so the container could not start what it needed.", l.Refused))
	}
	if l.Last != "" {
		text = append(text, "Last seen near the limit: "+l.Last+" UTC")
	}
	s := "Suggestion: set " + l.Compose + " in the compose file, which is " + containermetrics.Format(res, l.Suggested) + "."
	if l.Preliminary {
		s += " It is a first estimate, because the history is shorter than 24 hours."
	}
	return subject, append(text, s)
}
