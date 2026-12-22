package engine

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// await waits in the queue until the run with ticket t may begin and returns what it waited for, empty when it
// began at once. The caller holds a hold on the working copy. A run that has to wait gives the hold up
// meanwhile, so the run before can move the working copy in a rollback or an update commit, and takes it back
// under the working-copy lock; moved, when set, is then called with that lock still held. On an error the run
// must not begin and holds the hold again all the same; errNotBegun means ctx ended, by the engine closing or
// by Cancel, or proceed answered false, see Queue.wait.
func (e *Engine) await(ctx context.Context, t *ticket, proceed func() bool, moved func() error) (string, error) {
	q := e.cfg.Queue
	if q == nil {
		return "", nil
	}
	if l := q.tryBegin(t); l.begun && ctx.Err() == nil {
		return "", nil
	} else if l.begun {
		q.leave()
		return "", errNotBegun
	}
	e.releaseHold()
	waited, err := q.wait(ctx, t, proceed)
	e.lock.Lock()
	if err == nil && moved != nil {
		if err = moved(); err != nil {
			q.leave()
		}
	}
	e.share()
	return waited, err
}

// begin waits for the turn of a run started by start. The rollback of an update under observation joins at once;
// see Queue. A run that Cancel takes out of the line begins as unbegun.
func (r *run) begin() error {
	if r.undo != nil {
		r.e.cfg.Queue.join()
		return nil
	}
	waited, err := r.e.await(r.stop.ctx, r.ticket, nil, r.refresh)
	if r.e.cancelledInLine(r.stop.ctx, err) {
		r.unbegun = true
		return nil
	}
	if waited != "" && err == nil {
		r.rec.Started = r.e.cfg.Clock.Now().UTC()
		r.log.Printf("%s", waited)
	}
	return err
}

// refresh makes a run that waited deploy the stack as the working copy has it now, when a rollback or an update
// commit of another run moved the working copy meanwhile; the stack is refused then as Trigger refuses it. The
// caller holds the working-copy lock.
func (r *run) refresh() error {
	e := r.e
	at, err := r.b.Copy.Head(e.base)
	if err != nil || at == r.rec.Commit {
		return err
	}
	st, head, err := e.runnable(e.base, r.b, r.st.Name)
	if err != nil {
		return fmt.Errorf("the working copy moved to %s while the run waited: %w", at, err)
	}
	r.log.Printf("the working copy moved from %s to %s while the run waited", r.rec.Commit, head)
	r.st, r.rec.Commit = st, head
	return nil
}

// abandon ends a run that never began. Nothing is recorded, so the next poll or trigger decides about the stack
// again.
func (r *run) abandon(err error) {
	e := r.e
	e.cfg.Logger.Warn("run did not begin", "stack", r.rec.Stack, "run", r.rec.ID, "error", err)
	r.log.close()
	e.logs.remove(r.rec.ID)
	if r.held {
		e.releaseHold()
		r.held = false
	}
	e.unslot(r.rec.Stack)
}

// awaitStep is await for a step of the stack that asks proceed once more when its turn came, since the answer from before
// can be old by then.
func (e *Engine) awaitStep(ctx context.Context, stack string, proceed func() bool) (string, error) {
	waited, err := e.await(ctx, e.cfg.Queue.enqueue(stack), proceed, nil)
	if err == nil && proceed != nil && !proceed() {
		e.cfg.Queue.leave()
		return "", errNotBegun
	}
	return waited, err
}

// queuedStep waits for the turn of an update step or a promotion and prepares its run like stepRun; a return
// joins at once, see Queue. It begins nothing once the engine closes or proceed, when set, answers false, before
// or after the wait (errNotBegun). The run that is returned holds the turn; perform gives it up. A step that
// Cancel ended before it began is returned unbegun, without a turn, so it is recorded as cancelled.
func (e *Engine) queuedStep(b Binding, st stacks.Stack, deployed, trigger string, proceed func() bool) (*run, error) {
	stop := e.stepStopper(st.Name)
	var (
		waited string
		err    error
	)
	switch {
	case e.base.Err() != nil || (proceed != nil && !proceed()):
		return nil, errNotBegun
	case stop.ctx.Err() != nil:
		err = errNotBegun
	case trigger == TriggerReturn:
		e.cfg.Queue.join()
	default:
		waited, err = e.awaitStep(stop.ctx, st.Name, proceed)
	}
	unbegun := e.cancelledInLine(stop.ctx, err)
	if err != nil && !unbegun {
		return nil, err
	}
	r, err := e.stepRun(b, st, deployed, trigger)
	if err != nil {
		if !unbegun {
			e.cfg.Queue.leave()
		}
		return nil, err
	}
	r.stop, r.unbegun = stop, unbegun
	if waited != "" {
		r.log.Printf("%s", waited)
	}
	return r, nil
}
