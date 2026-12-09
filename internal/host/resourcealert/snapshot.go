package resourcealert

import (
	"fmt"
	"time"
)

const snapshotVersion = 1

// State is the saved level of one active subject.
type State struct {
	Subject
	Level Level     `json:"level"`
	Since time.Time `json:"since"`
}

// Snapshot is the exported state: the active subjects only, as ok needs no memory.
type Snapshot struct {
	Version int     `json:"version"`
	States  []State `json:"states"`
}

// Snapshot exports the active levels, sorted by subject.
func (e *Evaluator) Snapshot() Snapshot {
	snap := Snapshot{Version: snapshotVersion, States: []State{}}
	for _, a := range e.Active() {
		snap.States = append(snap.States, State{a.Subject, a.Level, a.Since})
	}
	return snap
}

// Restore replaces the state with a snapshot, so a restart does not report an active level again. Hold times
// count anew from the next measurement. A snapshot with an unknown version or level is refused and changes
// nothing.
func (e *Evaluator) Restore(s Snapshot) error {
	if s.Version != snapshotVersion {
		return fmt.Errorf("resource alert snapshot: unsupported version %d", s.Version)
	}
	tracks := map[Subject]*track{}
	for _, st := range s.States {
		if st.Level != LevelWarning && st.Level != LevelCritical {
			return fmt.Errorf("resource alert snapshot: invalid level %q for %s", st.Level, st.Kind)
		}
		tracks[st.Subject] = &track{level: st.Level, since: st.Since}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tracks = tracks
	return nil
}
