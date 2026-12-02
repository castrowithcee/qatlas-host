package engine

import (
	"context"
	"errors"
	"slices"
)

// The working copy's position is shared by every active run and claim (a hold, see start and claim) and
// moved only by poll's fast-forward, which needs no run active, and by an update's commit or a rollback, which
// need exclusive. New holds are taken only with the working-copy lock held, so exclusive owning that lock while
// holds is zero keeps everyone off the position. Nobody waits for holds with the lock held, which keeps two
// rollbacks and a poll from waiting on each other.
//
// The lock order is pollMu, then the working-copy lock, then the ref lock; each may be skipped. A poll's fetch
// holds pollMu and the ref lock and releases the ref lock before it takes the working-copy lock; in the engine
// only an update's commit and a rollback's revert hold the working-copy lock over a fetch or a push. Commands
// wait for the working-copy lock at most LockWait.

// exclusive waits until no hold is left and returns with the working-copy lock held. The caller holds
// neither a hold nor the lock.
func (e *Engine) exclusive(ctx context.Context) error {
	for {
		e.mu.Lock()
		n, idle := e.holds, e.idle
		e.mu.Unlock()
		if n > 0 {
			select {
			case <-idle:
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}
		if err := e.lockContext(ctx); err != nil {
			return err
		}
		e.mu.Lock()
		n = e.holds
		e.mu.Unlock()
		if n == 0 {
			return nil
		}
		e.lock.Unlock()
	}
}

// share turns the exclusive access back into a hold, without a gap another mover could use.
func (e *Engine) share() {
	e.mu.Lock()
	e.holds++
	e.mu.Unlock()
	e.lock.Unlock()
}

func (e *Engine) releaseHold() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.holds--
	if e.holds == 0 {
		close(e.idle)
		e.idle = make(chan struct{})
	}
}

// lockCommand takes the working-copy lock for a command: it gives up with ErrBusy after LockWait, which an
// update's commit and push or a rollback's revert can exceed.
func (e *Engine) lockCommand(ctx context.Context) error {
	wctx, cancel := context.WithTimeout(ctx, e.cfg.LockWait)
	defer cancel()
	if err := e.lockContext(wctx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return e.busy()
		}
		return err
	}
	return nil
}

// lockContext takes the working-copy lock unless ctx ends first; a lock taken too late is released.
func (e *Engine) lockContext(ctx context.Context) error {
	got := make(chan struct{})
	go func() {
		e.lock.Lock()
		close(got)
	}()
	select {
	case <-got:
		return nil
	case <-ctx.Done():
		go func() {
			<-got
			e.lock.Unlock()
		}()
		return ctx.Err()
	}
}

// Resume clears the pause of a stack after a failed rollback and the halt of its repair, and returns the pause,
// zero when only the repair was halted. A cleared halt starts the repair afresh. It starts no run: the failed
// commit stays marked, so the stack runs again on a new commit or a manual trigger. ErrNotPaused when neither
// is set.
func (e *Engine) Resume(name string) (Pause, error) {
	var was Pause
	err := e.update(func(s State) (State, error) {
		s = normalize(s)
		cur, ok := s.Stacks[name]
		halted := ok && cur.Repair != nil && cur.Repair.Halted != nil
		if !ok || (cur.Paused == nil && !halted) {
			return s, ErrNotPaused
		}
		if halted {
			cur.Repair = nil
		}
		if cur.Paused != nil {
			was = *cur.Paused
			cur.Paused = nil
			cur.Findings = slices.DeleteFunc(cur.Findings, func(f Finding) bool { return f.Kind == FindingPaused })
		}
		s.Stacks[name] = cur
		return s, nil
	})
	return was, err
}
