package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// UpdateBase is a stack as the working copy has it, or why it cannot be updated now.
type UpdateBase struct {
	Stack stacks.Stack
	Err   error
}

// CheckUpdate tells whether the stack can be updated now, refusing it as Update would, and returns the stack
// as the working copy has it. It changes nothing and holds nothing.
func (e *Engine) CheckUpdate(ctx context.Context, name string) (stacks.Stack, error) {
	r := e.CheckUpdates(ctx, []string{name})[0]
	return r.Stack, r.Err
}

// CheckUpdates is CheckUpdate for many stacks with one reading of the working copy; the answers have the order of names.
func (e *Engine) CheckUpdates(ctx context.Context, names []string) []UpdateBase {
	out := make([]UpdateBase, len(names))
	refuse := func(err error) []UpdateBase {
		for i := range out {
			out[i] = UpdateBase{Err: err}
		}
		return out
	}
	if e.cfg.Deployer == nil {
		return refuse(ErrNoDeployer)
	}
	b, err := e.cfg.Source()
	if err != nil {
		return refuse(err)
	}
	if err := e.lockCommand(ctx); err != nil {
		return refuse(err)
	}
	defer e.lock.Unlock()
	c, err := e.readCopy(ctx, b)
	if err != nil {
		return refuse(err)
	}
	snap, err := e.Snapshot()
	if err != nil {
		return refuse(err)
	}
	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	folders := newDiffCache(ctx, b.Copy)
	if len(names) > 1 {
		folders.ask(snap.State, c.list, c.head)
	}
	for i, name := range names {
		st, err := c.updatable(e, name)
		_, busy := snap.Active[name]
		switch {
		case err != nil:
		case closed:
			err = ErrStopped
		case busy:
			err = ErrRunActive
		default:
			_, err = updateBase(snap.State.Stacks[name], folders, st.Folder, c.head, false)
		}
		if out[i].Err = err; err == nil {
			out[i].Stack = st
		}
	}
	return out
}

// copyReading is the working copy as one command found it.
type copyReading struct {
	list    []stacks.Stack
	loadErr error
	local   map[string][]string // the local changes by folder
	head    string
	blocked map[string]string
}

// readCopy reads the working copy. The caller holds its lock.
func (e *Engine) readCopy(ctx context.Context, b Binding) (copyReading, error) {
	var c copyReading
	c.list, c.loadErr = e.LoadStacks(b.Dir) // before the status, as in poll
	changes, err := b.Copy.Status(ctx)
	if err != nil {
		return c, err
	}
	c.local = classify(changes, c.list)
	c.head, err = b.Copy.Head(ctx)
	c.blocked = b.blockedNames()
	return c, err
}

// updatable returns the stack, refusing it when it or the working copy has local changes or cannot be read.
func (c copyReading) updatable(e *Engine, name string) (stacks.Stack, error) {
	if local := c.local[folderOf(c.list, name)]; len(local) > 0 {
		return stacks.Stack{}, fmt.Errorf("%w: %s", ErrLocalChanges, e.localDetail(local))
	}
	if c.loadErr != nil {
		return stacks.Stack{}, fmt.Errorf("read stacks: %w", c.loadErr)
	}
	i := slices.IndexFunc(c.list, func(s stacks.Stack) bool { return s.Name == name })
	_, blocked := c.blocked[name]
	switch {
	case i < 0:
		return stacks.Stack{}, ErrUnknownStack
	case blocked:
		return stacks.Stack{}, ErrNameCollision
	case c.list[i].Err != nil:
		return stacks.Stack{}, fmt.Errorf("%w: %s", ErrUnreadable, e.text(c.list[i].Err.Error()))
	case c.list[i].EnvErr != nil:
		return stacks.Stack{}, fmt.Errorf("%w: %s", ErrNotUpdatable, e.text(c.list[i].EnvErr.Error()))
	}
	return c.list[i], nil
}

// updatable reads the stack from the working copy and refuses it when it or the working copy has local
// changes. It returns the stack and the working copy's HEAD. The caller holds the working-copy lock.
func (e *Engine) updatable(ctx context.Context, b Binding, name string) (stacks.Stack, string, error) {
	c, err := e.readCopy(ctx, b)
	if err != nil {
		return stacks.Stack{}, "", err
	}
	st, err := c.updatable(e, name)
	if err != nil {
		return stacks.Stack{}, "", err
	}
	return st, c.head, nil
}

// updateBase is updateBase of a stack with its stored state. The caller holds the working-copy lock.
func (e *Engine) updateBase(ctx context.Context, b Binding, name, folder, head string, pinOK bool) (string, error) {
	cur, _, err := e.Stack(name)
	if err != nil {
		return "", err
	}
	return updateBase(cur, newDiffCache(ctx, b.Copy), folder, head, pinOK)
}

// updateBase returns the deployed commit of the stack, refusing a paused or pinned stack, one never deployed
// and one whose folder at head differs from the deployed one. A pinned stack is refused unless pinOK.
func updateBase(cur StackState, folders *diffCache, folder, head string, pinOK bool) (string, error) {
	switch {
	case cur.Paused != nil:
		return "", ErrPaused
	case cur.Down():
		return "", cur.downError()
	case cur.Pin != nil && !pinOK:
		return "", ErrPinned
	case cur.Deployed == "":
		return "", ErrNotDeployed
	}
	changed, err := folders.changed(cur.Deployed, head, folder)
	if err != nil {
		return "", err
	}
	if changed {
		return "", ErrUndeployed
	}
	return cur.Deployed, nil
}
