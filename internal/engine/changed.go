package engine

import (
	"sync/atomic"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// stateStore is the state file that tells a listener after every stored change.
type stateStore struct {
	*configfile.Store[State]
	changed atomic.Pointer[func()]
}

func (s *stateStore) Update(change func(State) (State, error)) (configfile.Revision, error) {
	rev, err := s.Store.Update(change)
	if err == nil {
		if f := s.changed.Load(); f != nil {
			(*f)()
		}
	}
	return rev, err
}

// OnChange sets the function that runs after every stored change of the state: a run, a record of the monitor,
// a mark. It must return quickly and may be set once, before the engine runs.
func (e *Engine) OnChange(f func()) { e.store.changed.Store(&f) }
