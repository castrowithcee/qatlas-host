package service

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
)

// limitsService assesses the limits of the running containers from the metrics of the runtime database.
type limitsService struct {
	// store is nil when the runtime database could not be opened.
	store *containermetrics.Store
	now   func() time.Time

	// The last assessment, kept for limitsFresh: every list of the stacks asks for it, and readings come once a minute.
	mu   sync.Mutex
	at   time.Time
	last []containermetrics.ContainerLimits
}

const limitsFresh = time.Minute

// assess returns the assessment of every running container of the instance, at most limitsFresh old.
func (s *limitsService) assess(ctx context.Context) ([]containermetrics.ContainerLimits, error) {
	return s.assessWith(ctx, false)
}

// assessWith is assess; with fresh it calculates again whatever the age of the last one, as the warning does
// after a refused process.
func (s *limitsService) assessWith(ctx context.Context, fresh bool) ([]containermetrics.ContainerLimits, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	if age := now.Sub(s.at); !fresh && !s.at.IsZero() && age >= 0 && age < limitsFresh {
		return s.last, nil
	}
	list, err := s.store.Limits(ctx, now)
	if err != nil {
		return nil, err
	}
	s.at, s.last = now, list
	return list, nil
}

// registerContainerLimitsCommand registers container.limits, a read of the whole instance.
func registerContainerLimitsCommand(r *control.Registry, s *limitsService) error {
	return r.Register(control.ContainerLimitsCommand, reading(func(ctx context.Context, _ json.RawMessage) (any, error) { return s.read(ctx) }))
}

func (s *limitsService) read(ctx context.Context) (control.ContainerLimitsResult, error) {
	if s == nil || s.store == nil {
		return control.ContainerLimitsResult{}, control.NewError(control.CodeNoMetrics, "the runtime database of this deploy service cannot be used, so it keeps no history of the containers")
	}
	list, err := s.assess(ctx)
	if err != nil {
		return control.ContainerLimitsResult{}, err
	}
	res := control.ContainerLimitsResult{Containers: make([]control.ContainerLimit, 0, len(list))}
	for _, c := range list {
		out := control.ContainerLimit{Stack: printable(c.Stack), Name: printable(c.Container), Service: printable(c.Service)}
		for _, n := range c.Near {
			out.Near = append(out.Near, control.LimitNear{Resource: string(n.Resource), Peak: n.Peak, Limit: n.Limit, Percent: n.Percent,
				Hits: n.Hits, Last: n.Last, Immediate: n.Immediate, Detail: n.Detail(), Suggestion: limitSuggestion(n.Suggestion)})
		}
		for _, m := range c.Missing {
			out.Missing = append(out.Missing, limitSuggestion(m))
		}
		res.Containers = append(res.Containers, out)
	}
	return res, nil
}

func limitSuggestion(s containermetrics.Suggestion) control.LimitSuggestion {
	return control.LimitSuggestion{Resource: string(s.Resource), Value: s.Value, Compose: s.Compose(), Text: s.Text(), Preliminary: s.Preliminary}
}

// limitHints are the findings of a stack check about the limits of the running containers, by stack. Without a
// readable history it finds none.
func (r *repoService) limitHints(ctx context.Context) map[string]stackcheck.ResourceLimits {
	res, err := r.limits.read(ctx)
	if err != nil {
		return nil
	}
	out := map[string]stackcheck.ResourceLimits{}
	for _, c := range res.Containers {
		l := out[c.Stack]
		for _, n := range c.Near {
			l.Near = append(l.Near, stackcheck.LimitHint{Container: c.Name, Cause: "container " + c.Name + ": " + n.Detail,
				Fix: "Raise the limit: " + n.Suggestion.Text + "."})
		}
		if len(c.Missing) > 0 {
			var lines []string
			for _, m := range c.Missing {
				lines = append(lines, m.Compose)
			}
			l.Missing = append(l.Missing, stackcheck.LimitHint{Container: c.Name,
				Cause: "container " + c.Name + " has no limit for " + missingNames(c.Missing) + ", so it can take all of it from the other containers and the host",
				Fix:   "Set a limit in the compose file, for example " + strings.Join(lines, " and ") + ", from the history of the container" + preliminaryNote(c.Missing) + "."})
		}
		out[c.Stack] = l
	}
	return out
}

func missingNames(list []control.LimitSuggestion) string {
	names := make([]string, len(list))
	for i, m := range list {
		names[i] = m.Resource
	}
	return strings.Join(names, " and ")
}

// preliminaryNote says that the values come from less than a day of history.
func preliminaryNote(list []control.LimitSuggestion) string {
	for _, m := range list {
		if m.Preliminary {
			return " (preliminary: the history is shorter than 24 hours)"
		}
	}
	return ""
}
