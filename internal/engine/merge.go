package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// mergePlan is followPlan for a merge: the same preview, but a branch that holds the remote already has nothing
// to merge, and every stack the merge touches (a stack that is deployed again or whose folder differs between
// head and remote) must load now (ErrUnreadable). The caller holds the working-copy lock and the ref lock.
func (e *Engine) mergePlan(ctx context.Context, b Binding) (FollowPlan, error) {
	plan, err := e.followPlan(ctx, b)
	if err != nil {
		return plan, err
	}
	if ok, err := b.Copy.IsAncestor(ctx, plan.Remote, plan.Head); err != nil {
		return plan, err
	} else if ok {
		return plan, gitrepo.ErrNothingToMerge
	}
	list, err := stacks.Load(b.Dir)
	if err != nil {
		return plan, fmt.Errorf("read stacks: %w", err)
	}
	moved, err := b.Copy.ChangedFolders(ctx, plan.Head, plan.Remote)
	if err != nil {
		return plan, err
	}
	for _, st := range list {
		touched := slices.Contains(plan.Redeploy, st.Name) || slices.Contains(moved, st.Folder)
		if touched && st.Err != nil {
			return plan, fmt.Errorf("%w: %s: %s", ErrUnreadable, st.Name, e.text(st.Err.Error()))
		}
	}
	return plan, nil
}

// CheckMergeRemote returns the plan of MergeRemote and changes nothing.
func (e *Engine) CheckMergeRemote(ctx context.Context) (FollowPlan, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return FollowPlan{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return FollowPlan{}, err
	}
	defer e.lock.Unlock()
	e.refs.Lock()
	defer e.refs.Unlock()
	return e.mergePlan(ctx, b)
}

// MergeRemote merges the remote commit into the branch and publishes the result (see gitrepo.Repo.MergeRemote),
// then wakes the poll. head and remote are what CheckMergeRemote showed: another head is gitrepo.ErrHeadMoved,
// another remote commit gitrepo.ErrRemoteMoved. The checks of CheckMergeRemote apply. It returns the merge
// commit and the plan; with gitrepo.ErrMergedNotFollowed the commit is returned as well, because it is pushed.
func (e *Engine) MergeRemote(ctx context.Context, head, remote string) (string, FollowPlan, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return "", FollowPlan{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return "", FollowPlan{}, err
	}
	defer e.lock.Unlock()
	e.refs.Lock()
	defer e.refs.Unlock()
	plan, err := e.mergePlan(ctx, b)
	switch {
	case err != nil:
		return "", plan, err
	case plan.Head != head:
		return "", plan, gitrepo.ErrHeadMoved
	case plan.Remote != remote:
		return "", plan, gitrepo.ErrRemoteMoved
	}
	commit, err := b.Copy.MergeRemote(ctx, head, remote)
	if err != nil && !errors.Is(err, gitrepo.ErrMergedNotFollowed) {
		return "", plan, err
	}
	e.cfg.Logger.Info("remote merged into the local commits and pushed", "commit", commit, "commits", len(plan.Commits))
	e.Wake()
	return commit, plan, err
}
