package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// followHint tells how to leave a working copy whose branch has commits the remote lacks.
const followHint = "run 'sudo qhost source follow-remote <id|path>' to follow the remote and keep the local commits under a ref, or 'sudo qhost source merge-remote <id|path>' to merge the remote into them"

// errDiverged is the refusal of a change that needs the working copy to follow a new commit it cannot reach.
var errDiverged = errors.New("the working copy has commits the branch lacks and cannot follow a new commit; nothing was pushed; " + followHint)

// followFailure puts followHint before a failed fast-forward when the branch has commits the remote commit lacks,
// so that cutting a long error from git short never drops it.
func followFailure(ctx context.Context, wc WorkingCopy, head, remote string, err error) error {
	if err == nil {
		return nil
	}
	if ok, aerr := wc.IsAncestor(ctx, head, remote); aerr == nil && !ok {
		return fmt.Errorf("%s; %w", followHint, err)
	}
	return err
}

// maxFollowCommits bounds the local commits a FollowPlan lists.
const maxFollowCommits = 50

// FollowPlan is what following the remote would do: the commits the branch would leave behind (kept under a ref)
// and the stacks the next poll deploys again, because they differ between their deployed commit and the remote.
type FollowPlan struct {
	Head, Remote string
	Commits      []gitrepo.Commit
	Truncated    bool
	Redeploy     []string
}

// followPlan checks that the branch can follow its remote and returns the plan. The caller holds the
// working-copy lock and the ref lock. It refuses with ErrRunActive while a run is active, with
// gitrepo.ErrNothingToFollow when the branch has no commit the remote lacks, and with ErrLocalChanges when a
// stack that the follow touches or deploys again has local changes.
func (e *Engine) followPlan(ctx context.Context, b Binding) (FollowPlan, error) {
	if e.activeCount() > 0 {
		return FollowPlan{}, ErrRunActive
	}
	plan := FollowPlan{}
	var err error
	if plan.Head, err = b.Copy.Head(ctx); err != nil {
		return plan, err
	}
	if plan.Remote, err = b.Copy.RemoteHead(ctx); err != nil {
		return plan, err
	}
	if ok, err := b.Copy.IsAncestor(ctx, plan.Head, plan.Remote); err != nil {
		return plan, err
	} else if ok {
		return plan, gitrepo.ErrNothingToFollow
	}
	if plan.Commits, plan.Truncated, err = b.Copy.LocalCommits(ctx, plan.Remote, maxFollowCommits); err != nil {
		return plan, err
	}
	plan.Redeploy, err = e.followStacks(ctx, b, plan)
	return plan, err
}

// followStacks returns the stacks the poll deploys again once the branch is at plan.Remote, sorted, and refuses
// with ErrLocalChanges when one of them, or any stack whose files the move changes, has local changes.
func (e *Engine) followStacks(ctx context.Context, b Binding, plan FollowPlan) ([]string, error) {
	list, err := stacks.Load(b.Dir)
	if err != nil {
		return nil, fmt.Errorf("read stacks: %w", err)
	}
	snap, err := e.snapshot()
	if err != nil {
		return nil, err
	}
	changes, err := b.Copy.Status(ctx)
	if err != nil {
		return nil, err
	}
	moved, err := b.Copy.ChangedFolders(ctx, plan.Head, plan.Remote)
	if err != nil {
		return nil, err
	}
	local := classify(changes, list)
	folders := &diffCache{ctx: ctx, copy: b.Copy, memo: map[[2]string][]string{}}
	var redeploy []string
	for _, st := range list {
		deployed := snap.Stacks[st.Name].Deployed
		// A stack that cannot be compared is deployed again at worst, so it counts.
		changed, err := folders.changed(deployed, plan.Remote, st.Folder)
		again := deployed != "" && (changed || err != nil)
		if again {
			redeploy = append(redeploy, st.Name)
		}
		if paths := local[st.Folder]; len(paths) > 0 && (again || slices.Contains(moved, st.Folder)) {
			return nil, fmt.Errorf("%w (%s): %s", ErrLocalChanges, st.Name, e.localDetail(paths))
		}
	}
	slices.Sort(redeploy)
	return redeploy, nil
}

// CheckFollowRemote returns the plan of FollowRemote and changes nothing.
func (e *Engine) CheckFollowRemote(ctx context.Context) (FollowPlan, error) {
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
	return e.followPlan(ctx, b)
}

// FollowRemote saves the local commits of the branch under a ref of their own and moves the branch to the
// remote commit (see gitrepo.Repo.FollowRemote), then wakes the poll, which deploys what changed. head and
// remote are what CheckFollowRemote showed: another head is gitrepo.ErrHeadMoved, another remote commit
// gitrepo.ErrRemoteMoved. The checks of CheckFollowRemote apply. It returns the ref and the plan it followed.
func (e *Engine) FollowRemote(ctx context.Context, head, remote string) (string, FollowPlan, error) {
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
	plan, err := e.followPlan(ctx, b)
	switch {
	case err != nil:
		return "", plan, err
	case plan.Head != head:
		return "", plan, gitrepo.ErrHeadMoved
	case plan.Remote != remote:
		return "", plan, gitrepo.ErrRemoteMoved
	}
	ref, err := b.Copy.FollowRemote(ctx, head, remote)
	if err != nil {
		return "", plan, err
	}
	e.cfg.Logger.Info("working copy follows the remote", "kept", ref, "commits", len(plan.Commits))
	e.Wake()
	return ref, plan, nil
}

// UndoFollow moves the branch back to the commit kept under ref (see gitrepo.Repo.UndoFollow), as long as the
// branch is at head and that is the remote commit. Like a follow it refuses while a run is active and when a
// stack the move touches has local changes.
func (e *Engine) UndoFollow(ctx context.Context, ref, head string) error {
	b, err := e.cfg.Source()
	if err != nil {
		return err
	}
	if err := e.lockCommand(ctx); err != nil {
		return err
	}
	defer e.lock.Unlock()
	e.refs.Lock()
	defer e.refs.Unlock()
	if e.activeCount() > 0 {
		return ErrRunActive
	}
	kept, err := b.Copy.KeptRefs(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(kept, func(k gitrepo.KeptRef) bool { return k.Ref == ref })
	if i < 0 {
		return gitrepo.ErrNoSuchKept
	}
	list, err := stacks.Load(b.Dir)
	if err != nil {
		return fmt.Errorf("read stacks: %w", err)
	}
	changes, err := b.Copy.Status(ctx)
	if err != nil {
		return err
	}
	moved, err := b.Copy.ChangedFolders(ctx, head, kept[i].Commit)
	if err != nil {
		return err
	}
	local := classify(changes, list)
	for _, st := range list {
		if paths := local[st.Folder]; len(paths) > 0 && slices.Contains(moved, st.Folder) {
			return fmt.Errorf("%w (%s): %s", ErrLocalChanges, st.Name, e.localDetail(paths))
		}
	}
	if err := b.Copy.UndoFollow(ctx, ref, head); err != nil {
		return err
	}
	e.Wake()
	return nil
}

// KeptRefs lists the refs under which following the remote kept local commits, newest first.
func (e *Engine) KeptRefs(ctx context.Context) ([]gitrepo.KeptRef, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return nil, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return nil, err
	}
	defer e.lock.Unlock()
	return b.Copy.KeptRefs(ctx)
}
