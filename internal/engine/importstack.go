package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

var (
	// ErrImportUnclear means nobody can tell whether the branch has the commit of an import. Its files stay in the
	// working copy and the stack stays stopped, so that it never runs without its data.
	ErrImportUnclear = errors.New("it is not certain whether the branch has the commit of the import")
	// ErrSourceIgnores means the ignore rules of the source cover a file that an import has to commit.
	ErrSourceIgnores = errors.New("the ignore rules of the source leave the file out")
)

// StackImport is a stack that comes into the working copy in one commit. Place puts its files there and TakeBack takes
// away whatever Place did. Paths are the files of the commit, relative to the working copy; one that the source ignores
// is left out, unless it is a compose file or one of Needed. Who is named in the message.
type StackImport struct {
	Name, Folder    string
	Paths, Needed   []string
	Who             string
	Place, TakeBack func() error
}

// ImportStack brings the stack into the working copy, commits it on top of the head, with a push when the source has a
// remote, and wakes the poll. The stack gets the stopped mark first, and nothing else has the working copy meanwhile, so
// no poll starts it. What the engine remembers of a removed stack of the name goes. A remote that moved is caught up with
// once, as in CommitChanges.
//
// After an error the files and the mark are gone again, except for ErrImportUnclear and a TakeBack that failed.
func (e *Engine) ImportStack(ctx context.Context, x StackImport) (string, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return "", err
	}
	if err := e.lockCommand(ctx); err != nil {
		return "", err
	}
	defer e.lock.Unlock()
	// A catch-up moves the working copy, which no run may see.
	if e.activeCount() > 0 {
		return "", e.busy()
	}
	e.refs.Lock()
	defer e.refs.Unlock()
	if c, err := b.Copy.Conflict(ctx); err != nil {
		return "", err
	} else if c.Open() {
		return "", gitrepo.ErrOperationOpen
	}
	old, had, err := e.Stack(x.Name)
	if err != nil {
		return "", err
	}
	list, err := e.LoadStacks(b.Dir)
	if err != nil {
		return "", fmt.Errorf("read stacks: %w", err)
	}
	if slices.ContainsFunc(list, func(st stacks.Stack) bool { return st.Name == x.Name }) {
		return "", ErrNameCollision
	}
	if err := e.setStack(x.Name, &StackState{Stopped: &Hold{Since: e.cfg.Clock.Now().UTC()}}); err != nil {
		return "", err
	}
	c, err := e.commitImport(ctx, b, x)
	switch {
	case err == nil:
		e.cfg.Logger.Info("stack imported into the source", "stack", x.Name, "commit", c)
		e.Wake()
		return c, nil
	case errors.Is(err, ErrImportUnclear):
		return "", err
	}
	if berr := x.TakeBack(); berr != nil {
		return "", fmt.Errorf("%w; its files could not be taken out of the source again: %w", err, berr)
	}
	if !had {
		return "", errors.Join(err, e.setStack(x.Name, nil))
	}
	return "", errors.Join(err, e.setStack(x.Name, &old))
}

// setStack replaces what the engine remembers of a stack; nil forgets it.
func (e *Engine) setStack(name string, st *StackState) error {
	return e.update(func(s State) (State, error) {
		s = normalize(s)
		if delete(s.Stacks, name); st != nil {
			s.Stacks[name] = *st
		}
		return s, nil
	})
}

// commitImport places the files and commits them. The caller has the working copy to itself and holds the ref lock.
func (e *Engine) commitImport(ctx context.Context, b Binding, x StackImport) (string, error) {
	if err := x.Place(); err != nil {
		return "", err
	}
	for attempt := 1; ; attempt++ {
		paths, list, err := e.importPaths(ctx, b, x)
		if err != nil {
			return "", err
		}
		head, err := b.Copy.Head(ctx)
		if err != nil {
			return "", err
		}
		c, err := b.Copy.CommitPaths(ctx, head, paths, list, fmt.Sprintf("Import stack %s by %s", x.Name, x.Who))
		if err == nil {
			return c, nil
		}
		if e.importUnclear(ctx, b.Copy, head, err) {
			return "", fmt.Errorf("%w: %w", ErrImportUnclear, err)
		}
		if !errors.Is(err, gitrepo.ErrPushRejected) || attempt > 1 {
			return "", err
		}
		if _, err := e.catchUp(ctx, b.Copy); err != nil {
			return "", err
		}
	}
}

// importPaths are the files of the commit that the source does not ignore, and the stacks to judge them by: a file below
// a writable mount is committed when it is chosen, as it was versioned on the old host.
func (e *Engine) importPaths(ctx context.Context, b Binding, x StackImport) (paths []string, list []stacks.Stack, err error) {
	if list, err = e.LoadStacks(b.Dir); err != nil {
		return nil, nil, fmt.Errorf("read stacks: %w", err)
	}
	i := slices.IndexFunc(list, func(st stacks.Stack) bool { return st.Folder == x.Folder })
	switch {
	case i < 0:
		return nil, nil, fmt.Errorf("%w: the folder %s is no stack", ErrUnreadable, x.Folder)
	case list[i].Err != nil:
		return nil, nil, fmt.Errorf("%w: %s", ErrUnreadable, e.text(list[i].Err.Error()))
	case list[i].Name != x.Name || b.blocked(x.Name) != nil:
		return nil, nil, ErrNameCollision
	}
	status, err := b.Copy.Status(ctx)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	for _, c := range status {
		seen[c.Path] = true
	}
	needed := slices.Clone(x.Needed)
	for _, f := range list[i].ComposeFiles {
		needed = append(needed, x.Folder+"/"+f)
	}
	for _, p := range x.Paths {
		if seen[p] {
			paths = append(paths, p)
		} else if slices.Contains(needed, p) {
			return nil, nil, &gitrepo.PathError{Path: p, Err: ErrSourceIgnores}
		}
	}
	list[i].BindMounts = nil
	return paths, list, nil
}

// importUnclear tells whether the commit of an import may be on the branch although CommitPaths reported cause: a push
// ended without a clear answer, or a step after the commit failed.
func (e *Engine) importUnclear(ctx context.Context, wc WorkingCopy, head string, cause error) bool {
	if strings.HasPrefix(cause.Error(), "push failed") && wc.Fetch(ctx) != nil {
		return true
	}
	now, err := wc.Head(ctx)
	if err != nil {
		return true
	}
	remote, err := wc.RemoteHead(ctx)
	switch {
	case err != nil:
		return true
	case errors.Is(cause, gitrepo.ErrHeadMoved):
		// A person committed in the folder. The remote is elsewhere only when the push came before that.
		return remote != head && remote != now
	case strings.HasPrefix(cause.Error(), "push failed"):
		return remote != head
	}
	return now != head
}
