package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ResolveConflict resolves one unmerged path of an open merge (see gitrepo.Repo.ResolveConflict), bound to the
// head and merge head the caller read. The stack of the path holds its run slot, so ErrRunActive refuses it
// while that stack runs. The stack does not have to load: a conflicted compose file never does, and nothing is
// committed here, so the load is checked at CommitMerge.
func (e *Engine) ResolveConflict(ctx context.Context, head, mergeHead, path string, take gitrepo.Take) error {
	b, err := e.cfg.Source()
	if err != nil {
		return err
	}
	if err := e.lockCommand(ctx); err != nil {
		return err
	}
	defer e.lock.Unlock()
	list, err := e.LoadStacks(b.Dir)
	if err != nil {
		return err
	}
	if folder, inStack, _ := gitrepo.ChangeOwner(gitrepo.Change{Path: path, Code: "UU"}, list); inStack {
		if i := slices.IndexFunc(list, func(s stacks.Stack) bool { return s.Folder == folder }); i >= 0 {
			release, err := e.claim(list[i].Name, "resolve")
			if err != nil {
				return err
			}
			defer release()
		}
	}
	if err := b.Copy.ResolveConflict(ctx, head, mergeHead, path, take); err != nil {
		return err
	}
	e.Wake()
	return nil
}

// CommitMerge ends an open merge whose paths are all resolved (see gitrepo.Repo.CommitMerge), with who named in
// the message, and wakes the poll. head and mergeHead are the commits the caller read the conflict at. The
// merge can change any file, so it holds the run slot of every stack of the folder (ErrRunActive), and every
// one of them must load (ErrUnreadable): the files the merge touches are not known before the commit, so no
// stack is excluded. It cannot be forced. It returns the merge commit.
func (e *Engine) CommitMerge(ctx context.Context, head, mergeHead, who string) (string, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return "", err
	}
	if err := e.lockCommand(ctx); err != nil {
		return "", err
	}
	defer e.lock.Unlock()
	e.refs.Lock()
	defer e.refs.Unlock()
	list, err := e.LoadStacks(b.Dir)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(list))
	for _, s := range list {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := stackErr(list, name); err != nil {
			return "", fmt.Errorf("%w: %s: %s", ErrUnreadable, name, e.text(err.Error()))
		}
		release, err := e.claim(name, "merge")
		if err != nil {
			return "", err
		}
		defer release()
	}
	c, err := b.Copy.CommitMerge(ctx, head, mergeHead, fmt.Sprintf("Merge commit %.12s by %s", mergeHead, who))
	if err != nil {
		return "", err
	}
	e.cfg.Logger.Info("merge committed", "commit", c)
	e.Wake()
	return c, nil
}

// MergeState returns the commit ids an open merge is bound to: the checked-out head and MERGE_HEAD. Both are
// empty when the open operation is not a merge.
func (e *Engine) MergeState(ctx context.Context) (head, mergeHead string, err error) {
	b, err := e.cfg.Source()
	if err != nil {
		return "", "", err
	}
	if err := e.lockCommand(ctx); err != nil {
		return "", "", err
	}
	defer e.lock.Unlock()
	if c, err := b.Copy.Conflict(ctx); err != nil || c.Operation != gitrepo.OpMerge {
		return "", "", err
	}
	if head, err = b.Copy.Head(ctx); err != nil {
		return "", "", err
	}
	mergeHead, err = b.Copy.MergeHead(ctx)
	return head, mergeHead, err
}
