package engine

import (
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

// ContainerFinding is what the engine itself reports about one container that was not ready or failed. Apart
// from Probes and Lines it holds no text the container printed.
type ContainerFinding struct {
	Service  string `json:"service"`
	State    string `json:"state"`            // such as "restarting" or "exited"
	Health   string `json:"health,omitempty"` // empty without a healthcheck
	ExitCode int    `json:"exit_code"`
	// OOMKilled says Docker ended the container for lack of memory.
	OOMKilled bool `json:"oom_killed,omitempty"`
	Restarts  int  `json:"restarts"`
	// Probes are the last results of the healthcheck of a failed container, oldest first, at most
	// MaxFindingProbes. Their output is text of the container as Lines is.
	Probes []HealthProbe `json:"probes,omitempty"`
	// Lines are the last lines the container printed, at most MaxFindingLines. The engine redacts them and
	// reduces them to printable characters before the event carries them; they are text of the container,
	// never a format or a command.
	Lines []string `json:"log_lines,omitempty"`
	// Resources is the check of the resources of a failed container, nil when none was made.
	Resources *resourcecheck.Check `json:"resources,omitempty"`
}

// HealthProbe is one result of a healthcheck.
type HealthProbe struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output,omitempty"`
}

const (
	// MaxFindingLines bounds the log lines kept for one container.
	MaxFindingLines = 10
	// MaxFindingProbes bounds the healthcheck results kept for one container.
	MaxFindingProbes = 3
	// MaxFindingText bounds, in characters, one log line or healthcheck output of a stored finding.
	MaxFindingText = 300
)

// Findings are the containers that were not ready before a rollback. More counts those left out because the
// list is bounded.
type Findings struct {
	Containers []ContainerFinding
	More       int
}

// clone returns a finding that shares no memory with f.
func (f *ContainerFinding) clone() *ContainerFinding {
	if f == nil {
		return nil
	}
	c := *f
	c.Probes, c.Lines = slices.Clone(f.Probes), slices.Clone(f.Lines)
	c.Resources = f.Resources.Clone()
	return &c
}

func validateFailureCause(f *Failure) error {
	if f == nil {
		return nil
	}
	if len(f.Cause) > maxNameLen {
		return errors.New("invalid failure cause")
	}
	d := f.Finding
	if d == nil {
		return nil
	}
	long := func(s string) bool { return utf8.RuneCountInString(s) > MaxFindingText }
	if len(d.Service) > maxNameLen || len(d.State) > maxNameLen || len(d.Health) > maxNameLen ||
		len(d.Lines) > MaxFindingLines || len(d.Probes) > MaxFindingProbes || slices.ContainsFunc(d.Lines, long) ||
		slices.ContainsFunc(d.Probes, func(p HealthProbe) bool { return long(p.Output) }) {
		return errors.New("invalid failure finding")
	}
	return d.Resources.Validate()
}

// RecordFailureCause adds the cause and the finding of f to the open failure of the stack, if that is still the
// failure f, and tells whether it was. A failure that ended or was replaced meanwhile stays as it is. The
// caller redacts the text.
func (e *Engine) RecordFailureCause(stack string, f Failure) (bool, error) {
	f.Finding = f.Finding.clone()
	if err := validateFailureCause(&f); err != nil {
		return false, err
	}
	stored := false
	_, err := e.store.Update(func(s State) (State, error) {
		s = normalize(s)
		cur, ok := s.Stacks[stack]
		if !ok || cur.Failure == nil || cur.Failure.Kind != f.Kind || !cur.Failure.Since.Equal(f.Since) {
			return s, nil
		}
		next := *cur.Failure
		next.Cause, next.Finding = f.Cause, f.Finding
		cur.Failure = &next
		s.Stacks[stack], stored = cur, true
		return s, nil
	})
	return stored && err == nil, err
}
