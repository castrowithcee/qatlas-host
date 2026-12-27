package engine

import (
	"os"
	"sync"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// stateStore is the state file that tells a listener after every stored change. It keeps the state as last read, because
// the state of many stacks takes long to decode and every reading of the monitor and every status asks for it.
type stateStore struct {
	*configfile.Store[State]
	path    string
	changed atomic.Pointer[func()]

	mu   sync.Mutex
	file os.FileInfo // of the file the kept state was read from, nil when none is kept
	last State
}

func (s *stateStore) Update(change func(State) (State, error)) (configfile.Revision, error) {
	rev, err := s.Store.Update(change)
	s.mu.Lock()
	s.file, s.last = nil, State{}
	s.mu.Unlock()
	if err == nil {
		if f := s.changed.Load(); f != nil {
			(*f)()
		}
	}
	return rev, err
}

// load returns the stored state, which is shared: the caller clones what it hands on and changes nothing. Every write
// replaces the file, so one of another program is noticed too.
func (s *stateStore) load() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, serr := os.Lstat(s.path)
	if serr == nil && s.file != nil && os.SameFile(info, s.file) && info.Size() == s.file.Size() && info.ModTime().Equal(s.file.ModTime()) {
		return s.last, nil
	}
	st, _, err := s.LoadVersioned()
	s.file, s.last = nil, State{}
	if err == nil && serr == nil {
		s.file, s.last = info, st
	}
	return st, err
}

// OnChange sets the function that runs after every stored change of the state: a run, a record of the monitor,
// a mark. It must return quickly and may be set once, before the engine runs.
func (e *Engine) OnChange(f func()) { e.store.changed.Store(&f) }
