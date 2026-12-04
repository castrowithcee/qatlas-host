package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// CommitMerge ends an open merge whose paths are all resolved: it commits the index as it is with HEAD and
// MERGE_HEAD as the two parents, moves the checked-out branch to the commit and clears the merge state, as
// `git merge --continue` would, without running hooks. The commit is built from the index, so the resolutions
// are what is committed and the working copy is not read.
//
// expectHead and expectMergeHead are the full commit ids the caller read the conflict at: ErrHeadMoved and
// ErrConflictChanged when either differs now, ErrNotMerge unless the open operation is a merge, and a
// *PathError with ErrUnmerged while a path is still unresolved. message is sanitized and bounded here.
//
// With a remote, every commit the push would publish is scanned (*SecretsError), the local parent included,
// and the commit is pushed as a plain fast-forward, never forced (ErrPushRejected, *RemoteRejectedError). The
// branch moves only after the push succeeded. In local mode it moves in place of the push. There is no undo
// after a push. It returns the new commit id.
func (r *Repo) CommitMerge(ctx context.Context, expectHead, expectMergeHead, message string) (string, error) {
	if message = sanitizeLine(message, maxPathsMessageRunes); message == "" {
		return "", errors.New("the commit message is empty")
	}
	c, err := r.openMerge(ctx, expectHead, expectMergeHead)
	if err != nil {
		return "", err
	}
	branch, err := r.branch(ctx)
	if err != nil {
		return "", err
	}
	if len(c.Paths) > 0 {
		return "", &PathError{c.Paths[0], ErrUnmerged}
	}
	git := r.gitIn(ctx, identityEnv())
	tree, err := git("write-tree")
	if err != nil {
		return "", err
	}
	commit, err := git("commit-tree", tree, "-p", expectHead, "-p", expectMergeHead, "-m", message)
	if err != nil {
		return "", err
	}
	if !hexRe.MatchString(commit) {
		return "", errors.New("commit-tree returned no commit id")
	}
	if err := r.publishCommit(ctx, branch, commit); err != nil {
		return "", err
	}
	if _, err := r.run(ctx, true, maxErrorText, "update-ref", "-m", "qhost: commit merge", "refs/heads/"+branch, commit, expectHead); err != nil {
		if now, herr := r.Head(ctx); herr == nil && now != expectHead {
			return "", ErrHeadMoved
		}
		return "", fmt.Errorf("move the branch failed: %w", err)
	}
	if err := r.clearMergeState(ctx); err != nil {
		return "", fmt.Errorf("the merge is committed, but its state was not cleared: %w", err)
	}
	return commit, nil
}

// publishCommit scans and pushes the commit; in local mode there is nothing to publish.
func (r *Repo) publishCommit(ctx context.Context, branch, commit string) error {
	if r.cfg.Local {
		return nil
	}
	if err := r.scanUnpublished(ctx, branch, commit); err != nil {
		return err
	}
	err := r.Push(ctx, commit)
	var refused *RemoteRejectedError
	if err != nil && !errors.Is(err, ErrPushRejected) && !errors.As(err, &refused) && r.landed(ctx, commit) {
		// The push may fail after the remote took the commit; the remote branch is what counts.
		return nil
	}
	return err
}

// clearMergeState removes the state files an open merge leaves in the git directory. MERGE_HEAD goes first,
// since it alone marks the merge as open: if a later removal fails, Conflict already reads a clean state and
// only a stale commit message or merge mode is left behind. The files are removed directly because git
// refuses update-ref on a pseudoref, and merge --quit does not exist in every git version qhost supports.
func (r *Repo) clearMergeState(ctx context.Context) error {
	for _, name := range []string{"MERGE_HEAD", "AUTO_MERGE", "MERGE_MSG", "MERGE_MODE"} {
		_, p, err := r.gitPathExists(ctx, name)
		if err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
