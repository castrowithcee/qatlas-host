package engine

import (
	"maps"
	"slices"
)

// Snapshot is the state plus what holds the run slot of each stack right now.
type Snapshot struct {
	State State
	// Active has every stack whose slot is taken, by a run (its id) or by other work (its label); this is the
	// view of "anything is going on". Runs has only the stacks with a run in progress, by run id: a run has a
	// log and has not ended. The label of the work without a run is Active where Runs has no entry.
	Active map[string]string
	Runs   map[string]string
	// Claims counts, per stack, the starts and ends of work under the run slot that is no run (an action, a
	// backup). A change between two snapshots tells that such work overlapped the time between them.
	Claims map[string]uint64
	// Work are the times qhost held the slot of each stack since the service started, latest last, see WorkedAt.
	Work map[string][]Span
}

// Snapshot returns a copy of the engine's state.
func (e *Engine) Snapshot() (Snapshot, error) {
	e.mu.Lock()
	active := make(map[string]string, len(e.active))
	for k, v := range e.active {
		active[k] = v
	}
	runs := maps.Clone(e.runs)
	claims := maps.Clone(e.claims)
	work := make(map[string][]Span, len(e.work))
	for k, v := range e.work {
		work[k] = slices.Clone(v)
	}
	e.mu.Unlock()
	s, err := e.snapshot()
	return Snapshot{State: s, Active: active, Runs: runs, Claims: claims, Work: work}, err
}
