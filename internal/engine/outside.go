package engine

import (
	"errors"
	"slices"
	"time"
)

// StoppedOutside is the kind of the notice about an OutsideStop. It is no failure.
const StoppedOutside = "stopped-outside"

// OutsideStop marks a stack with containers that were stopped or removed outside qhost. Docker does not tell who
// did it. The containers stay as they are until they are started, by qhost or not. Since is the time of the latest
// of the stops. Whole is set when nothing of the stack is left running: no run starts it then, as after a stop
// through qhost. Without Whole the rest of the stack is monitored as always.
type OutsideStop struct {
	Since      time.Time          `json:"since"`
	Whole      bool               `json:"whole,omitempty"`
	Containers []OutsideContainer `json:"containers"`
}

// OutsideContainer is one container of an OutsideStop. ID is empty when only the service is known to be gone, and
// Service when only the ID is known. Removed is set when the container no longer exists; Since is when it was
// stopped, or when it was first missed.
type OutsideContainer struct {
	ID      string    `json:"id,omitempty"`
	Service string    `json:"service,omitempty"`
	Name    string    `json:"name,omitempty"`
	Removed bool      `json:"removed,omitempty"`
	Since   time.Time `json:"since"`
}

// ErrStoppedOutside is ErrStackStopped for a stack that was stopped outside qhost as a whole.
var ErrStoppedOutside error = stoppedOutside{}

type stoppedOutside struct{}

func (stoppedOutside) Error() string        { return "the stack was stopped outside qhost" }
func (stoppedOutside) Is(target error) bool { return target == ErrStackStopped }

// Down tells whether the stack as a whole was stopped on purpose, through qhost or outside it, so that only a start
// brings it back.
func (s StackState) Down() bool { return s.downError() != nil }

// downError is the refusal of whatever would start a stack that is Down, nil for any other.
func (s StackState) downError() error {
	switch {
	case s.Stopped != nil:
		return ErrStackStopped
	case s.Outside != nil && s.Outside.Whole:
		return ErrStoppedOutside
	}
	return nil
}

func validateOutside(o *OutsideStop) error {
	if o == nil {
		return nil
	}
	if o.Since.IsZero() || len(o.Containers) == 0 || len(o.Containers) > MaxMonitorServices {
		return errors.New("invalid outside stop")
	}
	for _, c := range o.Containers {
		if c.Since.IsZero() || (c.ID == "" && c.Service == "") || max(len(c.ID), len(c.Service), len(c.Name)) > maxNameLen {
			return errors.New("invalid container of an outside stop")
		}
	}
	return nil
}

func (o *OutsideStop) clone() *OutsideStop {
	if o == nil {
		return nil
	}
	c := *o
	c.Containers = slices.Clone(o.Containers)
	return &c
}

// without is o without the containers ids, nil when none is left. started says they run again.
func (o *OutsideStop) without(ids []string, started bool) *OutsideStop {
	c := o.clone()
	if c == nil {
		return nil
	}
	c.Containers = slices.DeleteFunc(c.Containers, func(x OutsideContainer) bool { return slices.Contains(ids, x.ID) })
	if len(c.Containers) == 0 {
		return nil
	}
	if started && len(c.Containers) < len(o.Containers) {
		c.Whole = false
	}
	return c
}

// RecordOutside stores what the monitor found stopped or removed outside qhost, nil when nothing is. seen is when its
// reading began: when qhost worked on the stack since then the mark may be about that work, so it is not stored, and
// neither is one for a stack stopped through qhost or without a state. stored tells whether it was.
func (e *Engine) RecordOutside(stack string, seen time.Time, o *OutsideStop) (stored bool, err error) {
	if o = o.clone(); o != nil {
		o.Since = o.Since.UTC()
		for i := range o.Containers {
			o.Containers[i].Since = o.Containers[i].Since.UTC()
		}
	}
	if err := validateOutside(o); err != nil {
		return false, err
	}
	// The slot is checked and the state written in one critical section, as in RecordReadiness.
	e.mu.Lock()
	defer e.mu.Unlock()
	if workedAt(e.work[stack], seen, 0) || startedSince(e.work[stack], seen) {
		return false, nil
	}
	err = e.update(func(s State) (State, error) {
		s = normalize(s)
		cur, ok := s.Stacks[stack]
		if !ok || (o != nil && cur.Stopped != nil) {
			return s, nil
		}
		cur.Outside, stored = o, true
		if !cur.Down() {
			cur.Findings = slices.DeleteFunc(cur.Findings, func(f Finding) bool { return f.Kind == FindingStopped })
		}
		s.Stacks[stack] = cur
		return s, nil
	})
	if err != nil {
		stored = false
	}
	return stored, err
}

// UpdateStoppedContainers adds and removes container IDs of the stack's stop marker in one step, so a stop
// through qhost and the monitor's cleanup never overwrite each other. What qhost stopped or started itself is no
// longer stopped outside it. A stack the engine has no state for is ignored.
func (e *Engine) UpdateStoppedContainers(stack string, add, remove []string) error {
	_, err := e.store.Update(func(s State) (State, error) {
		s = normalize(s)
		cur, ok := s.Stacks[stack]
		if !ok {
			return s, nil
		}
		ids := slices.DeleteFunc(slices.Clone(cur.StoppedContainers), func(id string) bool {
			return slices.Contains(remove, id) || slices.Contains(add, id)
		})
		ids = append(ids, add...)
		if err := validateMonitor(StackState{StoppedContainers: ids}); err != nil {
			return s, err
		}
		cur.StoppedContainers = ids
		cur.Outside = cur.Outside.without(add, false).without(remove, true)
		s.Stacks[stack] = cur
		return s, nil
	})
	return err
}

// forgetServices drops the services seen running before a run: it may add, remove or recreate them, so one that is
// gone after a run that was cut off is not taken for one removed outside qhost.
func (e *Engine) forgetServices(stack string) {
	err := e.update(func(s State) (State, error) {
		s = normalize(s)
		if cur, ok := s.Stacks[stack]; ok && len(cur.Services) > 0 {
			cur.Services = nil
			s.Stacks[stack] = cur
		}
		return s, nil
	})
	if err != nil {
		e.cfg.Logger.Warn("the services of the stack are not reset before its run", "stack", stack, "error", err)
	}
}
