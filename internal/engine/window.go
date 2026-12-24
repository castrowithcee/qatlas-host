package engine

import (
	"errors"
	"time"
)

// Results of a stack in a maintenance window. Only a window gives a stack one: a pause, a pin, the manual
// mode and every other trigger leave the stored result as it is.
const (
	// WindowUpdated is a window that rolled out at least one update step.
	WindowUpdated = "updated"
	// WindowNothingToDo is a window that found nothing to update.
	WindowNothingToDo = "nothing-to-do"
	// WindowSkipped is a window that did not update the stack for a reason not of the operator's making: a
	// failed registry check, a refused update, an unreadable stack or state.
	WindowSkipped = "skipped"
	// WindowDeferred is a window that closed before the stack was served, or that halted after a step ended not-ready.
	WindowDeferred = "deferred"
)

// WindowResult is what the last maintenance window did with a stack. Reason is the redacted fixed text of why a
// window skipped or deferred the stack; Class is the failure class of a registry check, empty for any other
// reason. SkippedInRow counts the windows in a row that ended skipped: updated and nothing-to-do reset it,
// deferred leaves it.
type WindowResult struct {
	At           time.Time `json:"at"`
	Result       string    `json:"result"`
	Reason       string    `json:"reason,omitempty"`
	Class        string    `json:"class,omitempty"`
	SkippedInRow int       `json:"skipped_in_row,omitempty"`
}

func validateWindow(w *WindowResult) error {
	if w == nil {
		return nil
	}
	switch w.Result {
	case WindowUpdated, WindowNothingToDo, WindowSkipped, WindowDeferred:
	default:
		return errors.New("invalid window result")
	}
	if w.At.IsZero() || w.SkippedInRow < 0 || len(w.Reason) > MaxUpdateText || len(w.Class) > maxNameLen {
		return errors.New("invalid window result")
	}
	return nil
}

// RecordWindow stores the result a stack got in the window that just ended. The counter is computed here from
// the stored result, so a caller cannot set it. It touches nothing else of the stack's state and
// ignores a stack the engine does not know.
func (e *Engine) RecordWindow(stack string, r WindowResult) error {
	r.At = r.At.UTC()
	r.Reason = e.text(r.Reason)
	if err := validateWindow(&r); err != nil {
		return err
	}
	return e.update(func(s State) (State, error) {
		s = normalize(s)
		if !s.knows(stack) {
			return s, nil
		}
		cur := s.Stacks[stack]
		r.SkippedInRow = SkippedInRowAfter(cur.Window, r.Result)
		cur.Window = &r
		s.Stacks[stack] = cur
		return s, nil
	})
}

// SkippedInRowAfter is the counter of a stack after a window that ended with result, given the stored result
// prev of the window before.
func SkippedInRowAfter(prev *WindowResult, result string) int {
	n := 0
	if prev != nil {
		n = prev.SkippedInRow
	}
	switch result {
	case WindowSkipped:
		return n + 1
	case WindowDeferred:
		return n
	}
	return 0
}
