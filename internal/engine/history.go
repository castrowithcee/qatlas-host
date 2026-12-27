package engine

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// LocalChanges is the part of a working copy that shows and changes local changes and reads the history.
type LocalChanges interface {
	Diff(ctx context.Context, path string) (text string, truncated bool, err error)
	Discard(ctx context.Context, paths []string) error
	Conflict(ctx context.Context) (gitrepo.Conflict, error)
	AbortConflict(ctx context.Context, expect gitrepo.Conflict) error
	MergeHead(ctx context.Context) (string, error)
	ResolveConflict(ctx context.Context, head, mergeHead, path string, take gitrepo.Take) error
	CommitMerge(ctx context.Context, expectHead, expectMergeHead, message string) (string, error)
	CommitPaths(ctx context.Context, expectHead string, paths []string, list []stacks.Stack, message string) (string, error)
	// RestorePaths commits files as an earlier commit has them; see gitrepo.Repo.RestorePaths.
	RestorePaths(ctx context.Context, from string, paths []string, list []stacks.Stack, message string) (string, error)
	UnfitPaths(paths []string) (map[string]gitrepo.Unfit, error)
	Log(ctx context.Context, limit int) (commits []gitrepo.Commit, truncated bool, err error)
	Show(ctx context.Context, commit string) (text string, truncated bool, err error)
	// The steps of following the remote past local commits; see gitrepo.Repo.FollowRemote.
	LocalCommits(ctx context.Context, remote string, limit int) (commits []gitrepo.Commit, truncated bool, err error)
	FollowRemote(ctx context.Context, expectHead, remote string) (string, error)
	UndoFollow(ctx context.Context, ref, expectHead string) error
	// MergeRemote merges the remote and publishes the merge; see gitrepo.Repo.MergeRemote.
	MergeRemote(ctx context.Context, expectHead, remote string) (string, error)
	KeptRefs(ctx context.Context) ([]gitrepo.KeptRef, error)
}

// History returns at most limit commits of the first-parent history of the working copy (see gitrepo.Repo.Log).
func (e *Engine) History(ctx context.Context, limit int) (commits []gitrepo.Commit, truncated bool, err error) {
	b, err := e.cfg.Source()
	if err != nil {
		return nil, false, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return nil, false, err
	}
	defer e.lock.Unlock()
	return b.Copy.Log(ctx, limit)
}

// ShowCommit returns the diff of one commit of that history, cut where gitrepo.Repo.Show cuts it.
func (e *Engine) ShowCommit(ctx context.Context, commit string) (text string, truncated bool, err error) {
	b, err := e.cfg.Source()
	if err != nil {
		return "", false, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return "", false, err
	}
	defer e.lock.Unlock()
	return b.Copy.Show(ctx, commit)
}
