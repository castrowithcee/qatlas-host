package engine

import (
	"errors"
	"time"
)

// FailureNotReady is the kind of a stack whose HTTP check does not pass while its containers run. It is never
// stored as a Failure: the monitor reports it, and RollbackUpdate takes it for a stack that was not ready at
// the end of its observation time.
const FailureNotReady = "not-ready"

// CauseNotReady is the Cause of the events of a run that rolled back an update because the stack was not ready
// at the end of its observation time; the notifier uses the same word.
const CauseNotReady = "not-ready"

// Readiness is whether a stack with an HTTP check answered it as wanted at its last check, Checked, and Since
// when it does or does not. Only the current state is kept, never a history and nothing of the answer.
type Readiness struct {
	Ready   bool      `json:"ready"`
	Checked time.Time `json:"checked"`
	Since   time.Time `json:"since"`
}

func validateReadiness(r *Readiness) error {
	if r != nil && (r.Checked.IsZero() || r.Since.IsZero() || r.Since.After(r.Checked)) {
		return errors.New("invalid readiness")
	}
	return nil
}

// track records what the run's result means for the versions and the readiness of the stack.
func (r *run) track(cur *StackState, rec RunRecord, now time.Time) {
	r.trackVersions(cur, rec, now)
	switch {
	case rec.Result == ResultNotReady:
		cur.Readiness = &Readiness{Checked: now, Since: now}
	case rec.Result == ResultRollbackFailed:
		// The stack is stopped and paused: there is nothing to check.
		cur.Readiness = nil
	case rec.Result == ResultSucceeded || rec.Result == ResultRolledBack:
		// The check of the run passed, the HTTP check included.
		cur.Readiness = nil
		if r.st.Rules != nil && r.st.Rules.Check.HTTP != nil {
			cur.Readiness = &Readiness{Ready: true, Checked: now, Since: now}
		}
	}
}

// cause is the Cause of the events of the run that rolls back the update.
func (u *undo) cause() string {
	if u.failure.Kind == FailureNotReady {
		return CauseNotReady
	}
	return CauseObservation
}

// RecordReadiness stores the readiness the monitor found for a stack, nil to remove it. It is stored only while
// no run or action holds the stack's slot and the stack's last run is still run (empty for none), so a reading
// made before a run never replaces what the run found; stored tells whether it was. A stack the engine has no
// state for is ignored.
func (e *Engine) RecordReadiness(stack, run string, rd *Readiness) (stored bool, err error) {
	if rd != nil {
		c := Readiness{Ready: rd.Ready, Checked: rd.Checked.UTC(), Since: rd.Since.UTC()}
		rd = &c
	}
	if err := validateReadiness(rd); err != nil {
		return false, err
	}
	// The slot is checked and the state written in one critical section, as a run records its result.
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, busy := e.active[stack]; busy {
		return false, nil
	}
	err = e.update(func(s State) (State, error) {
		s = normalize(s)
		cur, ok := s.Stacks[stack]
		if !ok || (cur.LastRun == nil && run != "") || (cur.LastRun != nil && cur.LastRun.ID != run) {
			return s, nil
		}
		cur.Readiness, stored = rd, true
		s.Stacks[stack] = cur
		return s, nil
	})
	if err != nil {
		stored = false
	}
	return stored, err
}
