package engine

import "sync"

// recordBatch collects the records made in Together. one keeps two calls of it apart; mu guards the rest and is taken
// after stateMu.
type recordBatch struct {
	one sync.Mutex

	mu   sync.Mutex
	open bool
	// state is what the records see, with the waiting changes made.
	state   State
	waiting []func(State) (State, error)
}

// Together writes the records of the monitor and of the registry checks that fn makes with one write of the state: a
// write costs the same for one stack as for a thousand. fn makes records only, waits for nothing and does not call
// Together. An error says that none of them was stored, although each of them said it was.
func (e *Engine) Together(fn func()) error {
	b := &e.batch
	b.one.Lock()
	defer b.one.Unlock()
	if err := e.openBatch(); err != nil {
		fn() // each record tells itself that the state cannot be read
		return nil
	}
	defer b.end(true)
	fn()
	// Others may add a record until the moment the batch ends, so it ends only while none waits.
	for !b.end(false) {
		e.mu.Lock()
		closed := e.closed
		e.mu.Unlock()
		if closed {
			return ErrStopped // the state of a source that was removed meanwhile is gone
		}
		if err := e.update(func(s State) (State, error) { return s, nil }); err != nil {
			return err
		}
	}
	return nil
}

// openBatch lets the records wait from now on. No write comes between the state they see and that moment.
func (e *Engine) openBatch() error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	s, err := e.snapshot()
	if err != nil {
		return err
	}
	b := &e.batch
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open, b.state = true, s
	return nil
}

// end lets the records be written on their own again and reports whether it did: with some waiting, only when forced,
// which drops them.
func (b *recordBatch) end(force bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.waiting) > 0 && !force {
		return false
	}
	b.open, b.state, b.waiting = false, State{}, nil
	return true
}

// record stores a change like update, or with the others of a Together that goes on. The change may run twice.
func (e *Engine) record(change func(State) (State, error)) error {
	b := &e.batch
	b.mu.Lock()
	if !b.open {
		b.mu.Unlock()
		return e.update(change)
	}
	defer b.mu.Unlock()
	next, err := change(b.state)
	if err == nil {
		b.state, b.waiting = next, append(b.waiting, change)
	}
	return err
}

// update changes the state, one write of this engine at a time. The records that wait in a Together go first, so that
// they never replace what came after them.
func (e *Engine) update(change func(State) (State, error)) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	b := &e.batch
	b.mu.Lock()
	waiting := b.waiting
	b.mu.Unlock()
	if _, err := e.store.Update(func(s State) (State, error) { return change(made(s, waiting)) }); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.open {
		return nil
	}
	b.waiting = b.waiting[len(waiting):]
	if s, err := e.snapshot(); err == nil {
		b.state = made(s, b.waiting)
	}
	return nil
}

// made returns s with the changes made. One that refuses the state as it is now has nothing to say any more.
func made(s State, changes []func(State) (State, error)) State {
	for _, c := range changes {
		if next, err := c(s); err == nil {
			s = next
		}
	}
	return s
}
