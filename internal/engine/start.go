package engine

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ErrStartNeedsDeploy refuses a start that would have to create containers from a state other than the deployed one.
var ErrStartNeedsDeploy = errors.New("containers or a network of the stack are missing and the repository has changed it since its last rollout, " +
	"so nothing was started. Deploy the stack with 'qhost stack deploy'")

// ErrStartRecreates refuses a start that only new containers can bring up: a network of the existing ones is gone, and
// Docker binds a container to the network it was created with.
var ErrStartRecreates = errors.New("a network of the stack is gone, so its containers cannot start again; nothing was changed. " +
	"They have to be created anew from the last rollout; volumes and data stay")

// ContainerCreator is implemented by a Deployer that can create the containers a start is missing. A Deployer
// without it only starts the existing ones.
type ContainerCreator interface {
	// MissingContainers reports whether a service of the stack has fewer containers than its compose files ask for.
	MissingContainers(ctx context.Context, stack stacks.Stack, log *Log) (bool, error)
	// Create creates the missing containers and networks and starts the stack. It recreates no container.
	Create(ctx context.Context, stack stacks.Stack, log *Log) error
	// NetworkGone reports whether no container of the stack runs and one of them needs a network that is gone.
	NetworkGone(ctx context.Context, stack stacks.Stack, log *Log) (bool, error)
	// Recreate creates every container of the stack anew, with the missing networks, and starts it. Volumes stay.
	Recreate(ctx context.Context, stack stacks.Stack, log *Log) error
}

// StartHeld starts the stack, clears its Stopped mark and checks it. Missing containers of a deployed stack are created,
// but only while the working copy has the deployed state, else ErrStartNeedsDeploy. Existing containers are recreated only
// when a network of theirs is gone and recreate allows it, else ErrStartRecreates. The caller holds the run slot of the
// stack, see WithStack.
func (e *Engine) StartHeld(ctx context.Context, st stacks.Stack, recreate bool) error {
	d := e.cfg.Deployer
	if d == nil {
		return ErrNoDeployer
	}
	start := d.Start
	cur, _, err := e.Stack(st.Name)
	if err != nil {
		return err
	}
	if c, ok := d.(ContainerCreator); ok && !cur.NeverDeployed() {
		missing, gone, err := startLacks(ctx, c, st)
		if err != nil {
			return err
		}
		if missing || gone {
			moved, err := e.StackMoved(ctx, st, cur.Deployed)
			if err != nil {
				return err
			}
			if moved {
				return ErrStartNeedsDeploy
			}
			start = c.Create
		}
		if gone {
			if !recreate {
				return ErrStartRecreates
			}
			start = c.Recreate
		}
	}
	if err := start(ctx, st, noLog); err != nil {
		return err
	}
	if _, err := e.setHold(ctx, st.Name, false, func(s *StackState) **Hold { return &s.Stopped }); err != nil {
		return err
	}
	return d.Check(ctx, st, noLog)
}

// startLacks tells what keeps a plain start from bringing the stack up: missing containers, or a gone network.
func startLacks(ctx context.Context, c ContainerCreator, st stacks.Stack) (missing, gone bool, err error) {
	if missing, err = c.MissingContainers(ctx, st, noLog); err != nil {
		return false, false, err
	}
	gone, err = c.NetworkGone(ctx, st, noLog)
	return missing, gone, err
}

// startNeedsDeploy tells whether StartHeld would refuse the stack with ErrStartNeedsDeploy. The caller holds the
// working-copy lock.
func (e *Engine) startNeedsDeploy(ctx context.Context, b Binding, st stacks.Stack, cur StackState) (bool, error) {
	c, ok := e.cfg.Deployer.(ContainerCreator)
	if !ok || cur.NeverDeployed() {
		return false, nil
	}
	missing, gone, err := startLacks(ctx, c, st)
	if err != nil || !missing && !gone {
		return false, err
	}
	return stackMoved(ctx, b.Copy, st, cur.Deployed)
}
