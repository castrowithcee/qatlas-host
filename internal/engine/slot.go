package engine

// claim takes the run slot of a stack for work that is no deployment run.
func (e *Engine) claim(name, label string) (release func(), err error) {
	if err := e.take(name, label); err != nil {
		return nil, err
	}
	e.countClaim(name)
	return func() {
		e.countClaim(name)
		e.free(name, true)
	}, nil
}

func (e *Engine) countClaim(name string) {
	e.mu.Lock()
	e.claims[name]++
	e.mu.Unlock()
}

// take takes the run slot of a stack and a hold on the working copy.
func (e *Engine) take(name, label string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return ErrStopped
	}
	if _, busy := e.active[name]; busy {
		return ErrRunActive
	}
	e.active[name] = label
	e.holds++
	e.wg.Add(1)
	return nil
}

// free gives up what take took; held is false when the hold was given up already.
func (e *Engine) free(name string, held bool) {
	e.unslot(name)
	e.finish(held)
}

func (e *Engine) unslot(name string) {
	e.mu.Lock()
	delete(e.active, name)
	delete(e.runs, name) // runs is a subset of active
	e.disarm(name)
	e.mu.Unlock()
}

// finish gives up the hold, if still held, and the run's place in the wait group.
func (e *Engine) finish(held bool) {
	if held {
		e.releaseHold()
	}
	e.wg.Done()
}

// endRun ends the run of the stack; between two update steps (no freeSlot) the slot stays with the work that
// holds it. With freeSlot the caller holds mu, otherwise endRun takes it; either way mu is released.
func (e *Engine) endRun(name string, freeSlot bool) {
	if !freeSlot {
		e.mu.Lock()
	}
	delete(e.runs, name)
	if freeSlot {
		delete(e.active, name)
		e.disarm(name)
	}
	e.mu.Unlock()
}
