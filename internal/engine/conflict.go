package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ErrNoConflict and ErrConflictChanged are those of gitrepo, so a caller needs one name for them.
var (
	ErrNoConflict      = gitrepo.ErrNoConflict
	ErrConflictChanged = gitrepo.ErrConflictChanged
)

// Conflict returns the operation left open in the working copy and its unmerged paths.
func (e *Engine) Conflict(ctx context.Context) (gitrepo.Conflict, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return gitrepo.Conflict{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return gitrepo.Conflict{}, err
	}
	defer e.lock.Unlock()
	return b.Copy.Conflict(ctx)
}

// AbortConflict takes the working copy back to before its open operation (see gitrepo.Repo.AbortConflict) and
// fails with ErrConflictChanged unless the conflict is expect. An open operation can touch every file, so it
// holds the run slot of every stack of the folder; unmerged paths alone only touch the stacks they lie in. It
// wakes the poll so that the findings are judged again at once.
func (e *Engine) AbortConflict(ctx context.Context, expect gitrepo.Conflict) error {
	b, err := e.cfg.Source()
	if err != nil {
		return err
	}
	if err := e.lockCommand(ctx); err != nil {
		return err
	}
	defer e.lock.Unlock()
	c, err := b.Copy.Conflict(ctx)
	if err != nil {
		return err
	}
	if !c.Open() {
		return ErrNoConflict
	}
	list, err := e.LoadStacks(b.Dir)
	if err != nil {
		return err
	}
	owners := conflictOwners(c, list)
	for _, name := range owners {
		release, err := e.claim(name, "abort")
		if err != nil {
			return err
		}
		defer release()
	}
	if err := b.Copy.AbortConflict(ctx, expect); err != nil {
		return err
	}
	e.Wake()
	return nil
}

// conflictOwners returns, sorted, the stacks an abort of c can touch: all with an open operation, else the
// stacks of the unmerged paths.
func conflictOwners(c gitrepo.Conflict, list []stacks.Stack) []string {
	folders := map[string]bool{}
	for _, p := range c.Paths {
		if folder, inStack, _ := gitrepo.ChangeOwner(gitrepo.Change{Path: p, Code: "UU"}, list); inStack {
			folders[folder] = true
		}
	}
	var owners []string
	for _, s := range list {
		if c.Operation != gitrepo.OpNone || folders[s.Folder] {
			owners = append(owners, s.Name)
		}
	}
	slices.Sort(owners)
	return slices.Compact(owners)
}

// explainConflict replaces a poll error by a plain finding while the folder has an open operation or unmerged
// paths: git's own text about them says neither what is open nor how to get out. Any other error stays.
func (e *Engine) explainConflict(ctx context.Context, b Binding, perr error) error {
	c, err := b.Copy.Conflict(ctx)
	if err != nil || !c.Open() {
		return perr
	}
	what := "unmerged files"
	if c.Operation != gitrepo.OpNone {
		what = "an unfinished " + c.Operation
	}
	return fmt.Errorf("the stacks folder has %s, so new commits are not taken over; run: sudo qhost source abort %s", what, b.Dir)
}
