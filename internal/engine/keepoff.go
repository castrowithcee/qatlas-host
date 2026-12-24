package engine

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ContainerKeeper is implemented by a Deployer that can leave containers of a stack off. With a Deployer without it
// the rollback of a run that failed at its backup starts the whole stack.
type ContainerKeeper interface {
	// StartExcept starts the existing containers of the stack but those with the IDs off; it creates none.
	StartExcept(ctx context.Context, stack stacks.Stack, off []string, log *Log) error
	// CheckExcept tells whether the containers of the stack but those with the IDs off work.
	CheckExcept(ctx context.Context, stack stacks.Stack, off []string, log *Log) error
}

// restart starts and checks the stack at the end of a rollback. A run that failed at its backup rolled nothing out,
// so the containers that were stopped on purpose before it stay off, as after any other backup.
func (r *run) restart(ctx context.Context) (up, check func() error) {
	d := r.e.cfg.Deployer
	up = func() error { return d.Up(ctx, r.st, r.log) }
	check = func() error { return d.Check(ctx, r.st, r.log) }
	k, ok := d.(ContainerKeeper)
	if !ok || !r.backupFailed {
		return up, check
	}
	cur, _, err := r.e.Stack(r.rec.Stack)
	if err != nil {
		r.log.Printf("the containers stopped on purpose are not known, the whole stack starts: %v", err)
		return up, check
	}
	if len(cur.StoppedContainers) == 0 && cur.Outside == nil {
		return up, check
	}
	off := append([]string(nil), cur.StoppedContainers...)
	if cur.Outside != nil {
		for _, c := range cur.Outside.Containers {
			if c.ID != "" {
				off = append(off, c.ID)
			}
		}
	}
	r.keptOff = true
	return func() error { return k.StartExcept(ctx, r.st, off, r.log) },
		func() error { return k.CheckExcept(ctx, r.st, off, r.log) }
}

// outsideAfter is the mark of a stop outside qhost after the run, which ends it unless the containers were left off.
func (r *run) outsideAfter(o *OutsideStop) *OutsideStop {
	if r.keptOff {
		return o
	}
	return nil
}
