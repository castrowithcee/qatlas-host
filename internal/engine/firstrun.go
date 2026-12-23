package engine

import (
	"context"
	"errors"
	"time"
)

// ErrRanBefore refuses work that is only for a stack that never ran.
var ErrRanBefore = errors.New("the stack ran before")

// MarkStopped sets or clears the stopped mark of the named stacks without looking at the working copy. It is for a
// source whose engine does not run yet, so that its first poll starts none of them.
func (e *Engine) MarkStopped(names []string, on bool) error {
	now := e.cfg.Clock.Now().UTC()
	return e.update(func(s State) (State, error) {
		s = normalize(s)
		for _, n := range names {
			cur := s.Stacks[n]
			if cur.Stopped = nil; on {
				cur.Stopped = &Hold{Since: now}
			}
			s.Stacks[n] = cur
		}
		return s, nil
	})
}

// awaitsFirstRun tells whether the stack carries the stopped mark and never ran.
func (s StackState) awaitsFirstRun() bool {
	return s.Stopped != nil && s.Deployed == "" && s.LastRun == nil
}

// NeverDeployed tells whether no run of the stack has ended well yet.
func (s StackState) NeverDeployed() bool { return s.Deployed == "" }

// AwaitsFirstRun refuses a stack that is not stopped or ran before.
func (e *Engine) AwaitsFirstRun(name string) error {
	cur, _, err := e.Stack(name)
	if err == nil && !cur.awaitsFirstRun() {
		err = ErrRanBefore
	}
	return err
}

// FirstRun clears the stop marks of a stack that is Down and that a start cannot bring up and starts its run as
// Trigger does, in one step: no poll comes between the two. That is a stack that was never deployed, or one
// StartHeld refuses with ErrStartNeedsDeploy. When the run does not start, the marks stay. Every other stack is
// refused with ErrRanBefore.
func (e *Engine) FirstRun(ctx context.Context, name string) (RunInfo, error) {
	if e.cfg.Deployer == nil {
		return RunInfo{}, ErrNoDeployer
	}
	b, err := e.cfg.Source()
	if err != nil {
		return RunInfo{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return RunInfo{}, err
	}
	defer e.lock.Unlock()
	st, head, err := e.runnable(ctx, b, name)
	if err != nil {
		return RunInfo{}, err
	}
	cur, _, err := e.Stack(name)
	if err != nil {
		return RunInfo{}, err
	}
	if !cur.Down() {
		return RunInfo{}, ErrRanBefore
	}
	if !cur.NeverDeployed() {
		needed, err := e.startNeedsDeploy(ctx, b, st, cur)
		if err != nil {
			return RunInfo{}, err
		}
		if !needed {
			return RunInfo{}, ErrRanBefore
		}
	}
	marks := func(stopped *Hold, outside *OutsideStop) error {
		return e.update(func(s State) (State, error) {
			s = normalize(s)
			c := s.Stacks[name]
			c.Stopped, c.Outside = stopped, outside
			s.Stacks[name] = c
			return s, nil
		})
	}
	if err := marks(nil, nil); err != nil {
		return RunInfo{}, err
	}
	info, err := e.start(b, st, head, TriggerManual, nil)
	if err != nil {
		return info, errors.Join(err, marks(cur.Stopped, cur.Outside))
	}
	return info, nil
}

// stoppedFinding says since when the stack is stopped and what starts it. One that was never deployed may have no
// containers to start.
func stoppedFinding(s StackState) Finding {
	if s.Stopped == nil {
		return Finding{Kind: FindingStopped, Detail: "stopped outside qhost since " + s.Outside.Since.UTC().Format(time.RFC3339) +
			"; no run starts until 'qhost stack start'"}
	}
	way := "no run starts until 'qhost stack start'"
	if s.NeverDeployed() {
		way = "it was never deployed: restore its data from a backup, or start it without with 'qhost stack deploy'"
	}
	return Finding{Kind: FindingStopped, Detail: "stopped by the operator since " + s.Stopped.Since.UTC().Format(time.RFC3339) + "; " + way}
}
