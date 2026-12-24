package gitrepo

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ErrNoCommit means the repository does not have the commit any more.
var ErrNoCommit = errors.New("the repository does not have the commit")

// RestorePaths commits, on top of HEAD, the state that paths have in the commit from: a file from has comes back with
// its content and mode, and one it lacks is deleted. The files of the working copy are neither read nor changed, so
// what differs there is a local change afterwards. Paths that HEAD has like from are left alone; when that is all of
// them, the error is ErrUnchanged. The host's own files are refused as in CommitPaths, and so is a path with an
// unresolved merge. Remote, scan, push and errors are those of CommitPaths. It returns the new commit id.
func (r *Repo) RestorePaths(ctx context.Context, from string, paths []string, list []stacks.Stack, message string) (string, error) {
	if !hexRe.MatchString(from) {
		return "", errors.New("commit must be a full lowercase commit id")
	}
	if message = sanitizeLine(message, maxPathsMessageRunes); message == "" {
		return "", errors.New("the commit message is empty")
	}
	if err := r.restorable(ctx, paths, list); err != nil {
		return "", err
	}
	branch, err := r.branch(ctx)
	if err != nil {
		return "", err
	}
	head, err := r.Head(ctx)
	if err != nil {
		return "", err
	}
	if _, err := r.revParse(ctx, from+"^{commit}"); errors.Is(err, ErrGitUnsafe) {
		return "", err
	} else if err != nil {
		return "", ErrNoCommit
	}
	var changed []string
	commit, err := r.buildCommit(ctx, head, message, func(git gitFunc, _ []string) error {
		for _, p := range slices.Compact(slices.Sorted(slices.Values(paths))) {
			moved, err := r.stageFrom(ctx, git, from, head, p)
			if err != nil {
				return err
			}
			if moved {
				changed = append(changed, p)
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return r.publishPaths(ctx, branch, commit, head, changed)
}

// stageFrom puts p into the index of git as the commit from has it and reports whether head has it otherwise.
func (r *Repo) stageFrom(ctx context.Context, git gitFunc, from, head, p string) (bool, error) {
	mode, blob, err := r.entryAt(ctx, from, p)
	if err != nil {
		return false, err
	}
	nowMode, now, err := r.entryAt(ctx, head, p)
	if err != nil || (mode == nowMode && blob == now) {
		return false, err
	}
	if blob == "" {
		_, err = git("update-index", "--force-remove", "--", p)
	} else {
		_, err = git("update-index", "--add", "--cacheinfo", mode+","+blob+","+p)
	}
	return err == nil, err
}

// restorable refuses the paths RestorePaths does not take.
func (r *Repo) restorable(ctx context.Context, paths []string, list []stacks.Stack) error {
	if len(paths) == 0 {
		return errors.New("there is no path to commit")
	}
	changes, err := r.Status(ctx)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := checkRepoPath(p); err != nil || strings.Contains("/"+p+"/", "/.git/") {
			return errors.New("the path must be a clean path of a file in the working copy")
		}
		if slices.ContainsFunc(changes, func(c Change) bool { return c.Path == p && isUnmerged(c.Code) }) {
			return &PathError{p, ErrUnmerged}
		}
		if _, _, own := ChangeOwner(Change{Path: p, Code: " M"}, list); own {
			return &PathError{p, ErrExcluded}
		}
	}
	return nil
}
