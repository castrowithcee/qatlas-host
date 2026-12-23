package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// The actions of StackAction.
const (
	ActionStart   = "start"
	ActionStop    = "stop"
	ActionRestart = "restart"
)

// ErrStackStopped means a restart or a run was refused because the stack was stopped; only a start clears the mark. It
// also matches ErrStoppedOutside.
var ErrStackStopped = errors.New("the stack was stopped by the operator")

// StackAction starts, stops or restarts the containers of a stack under its run slot, so it never overlaps a
// run. A stop sets the Stopped mark after the containers are stopped; a start clears it as soon as Compose has
// started the containers and then runs the check of the stack; a restart of a stopped stack is refused with
// ErrStackStopped. ErrNoDeployer without a deployer, ErrRunActive while a run is active. The containers are
// never created or removed: a start of a stack without containers fails.
func (e *Engine) StackAction(ctx context.Context, name, action string) error {
	d := e.cfg.Deployer
	if d == nil {
		return ErrNoDeployer
	}
	if action != ActionStart && action != ActionStop && action != ActionRestart {
		return fmt.Errorf("unknown stack action %q", action)
	}
	return e.WithStack(ctx, name, "stack "+action, func(ctx context.Context, st stacks.Stack, _ string) error {
		switch action {
		case ActionStop:
			return e.StopHeld(ctx, st)
		case ActionStart:
			return e.StartHeld(ctx, st)
		}
		cur, _, err := e.Stack(name)
		if err != nil {
			return err
		}
		if err := cur.downError(); err != nil {
			return err
		}
		if err := d.Restart(ctx, st, noLog); err != nil {
			return err
		}
		return d.Check(ctx, st, noLog)
	})
}

// noLog is the log of the actions, which leave no run log.
var noLog *Log

// StopHeld stops the containers of the stack and then sets its Stopped mark. The caller holds the run slot of the
// stack, see WithStack.
func (e *Engine) StopHeld(ctx context.Context, st stacks.Stack) error {
	if e.cfg.Deployer == nil {
		return ErrNoDeployer
	}
	if err := e.cfg.Deployer.Stop(ctx, st, noLog); err != nil {
		return err
	}
	_, err := e.setHold(ctx, st.Name, true, func(s *StackState) **Hold { return &s.Stopped })
	return err
}

// StartHeld starts the existing containers of the stack, clears its Stopped mark and checks it. The caller holds the run
// slot of the stack, see WithStack.
func (e *Engine) StartHeld(ctx context.Context, st stacks.Stack) error {
	if e.cfg.Deployer == nil {
		return ErrNoDeployer
	}
	if err := e.cfg.Deployer.Start(ctx, st, noLog); err != nil {
		return err
	}
	if _, err := e.setHold(ctx, st.Name, false, func(s *StackState) **Hold { return &s.Stopped }); err != nil {
		return err
	}
	return e.cfg.Deployer.Check(ctx, st, noLog)
}
