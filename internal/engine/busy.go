package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// BusyError is ErrBusy with what kept the working copy busy: the stacks with an active run, or none when the
// working-copy lock itself is held by an update's commit, a rollback or a move. Stack names are validated, so
// the text is safe to show.
type BusyError struct{ Runs []string }

func (b *BusyError) Error() string { return ErrBusy.Error() + ": " + b.Cause() }

// Is makes a BusyError match ErrBusy.
func (b *BusyError) Is(target error) bool { return target == ErrBusy }

// Cause says what holds the working copy.
func (b *BusyError) Cause() string {
	if len(b.Runs) == 0 {
		return "an update's commit, a rollback or a move holds it"
	}
	return "a run of " + strings.Join(b.Runs, ", ") + " is active"
}

// busy is the error of a command that gave up waiting for the working copy.
func (e *Engine) busy() error { return &BusyError{Runs: e.activeStacks()} }

func (e *Engine) activeStacks() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	names := make([]string, 0, len(e.active))
	for n := range e.active {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// SettingsHold says why SetSettings would be turned away now, without fetching or committing: the stacks with an
// active run, which it waits for, and the local changes in the stack's own folder as localDetail words them.
// Both are empty when nothing is in the way. It waits for the working-copy lock like LoadStack.
func (e *Engine) SettingsHold(ctx context.Context, name string) (runs []string, local string, err error) {
	b, err := e.cfg.Source()
	if err != nil {
		return nil, "", err
	}
	runs = e.activeStacks()
	if err := e.lockCommand(ctx); err != nil {
		return nil, "", err
	}
	defer e.lock.Unlock()
	changes, err := b.Copy.Status(ctx)
	if err != nil {
		return nil, "", err
	}
	list, err := stacks.Load(b.Dir)
	if err != nil {
		return nil, "", err
	}
	byStack, _ := classify(changes, list)
	if paths := byStack[folderOf(list, name)]; len(paths) > 0 {
		local = e.localDetail(paths)
	}
	return runs, local, nil
}
