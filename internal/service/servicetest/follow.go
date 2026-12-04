package servicetest

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// FollowState is what the fake keeps of following the remote: Local are the commits LocalCommits lists, Kept the
// refs KeptRefs lists, Err what FollowRemote and UndoFollow answer when set.
type FollowState struct {
	Local []gitrepo.Commit
	Kept  []gitrepo.KeptRef
	Err   error
}

// LocalCommits lists Local.
func (c *copyOf) LocalCommits(context.Context, string, int) ([]gitrepo.Commit, bool, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	return slices.Clone(c.g.Follow.Local), false, nil
}

// FollowRemote keeps the head under one more ref, moves the head to the remote and makes the branch a fast-forward
// of it, as gitrepo does; FollowErr makes it fail.
func (c *copyOf) FollowRemote(_ context.Context, head, remote string) (string, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	switch {
	case c.g.Follow.Err != nil:
		return "", c.g.Follow.Err
	case head != c.g.Head:
		return "", gitrepo.ErrHeadMoved
	case c.g.Remote != remote:
		return "", gitrepo.ErrRemoteMoved
	}
	ref := gitrepo.KeptRefPrefix + "20260102T030405Z"
	c.g.Follow.Kept = append(c.g.Follow.Kept, gitrepo.KeptRef{Ref: ref, Commit: head, Subject: "kept"})
	c.g.ops = append(c.g.ops, "follow "+ref)
	c.g.Head, c.g.NotAncestor = remote, false
	return ref, nil
}

// UndoFollow moves the head back to the commit of a kept ref while it is at the remote.
func (c *copyOf) UndoFollow(_ context.Context, ref, head string) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	if c.g.Follow.Err != nil {
		return c.g.Follow.Err
	}
	if head != c.g.Head {
		return gitrepo.ErrHeadMoved
	}
	for _, k := range c.g.Follow.Kept {
		if k.Ref == ref {
			c.g.ops = append(c.g.ops, "undo "+ref)
			c.g.Head, c.g.NotAncestor = k.Commit, true
			return nil
		}
	}
	return gitrepo.ErrNoSuchKept
}

// KeptRefs lists Kept.
func (c *copyOf) KeptRefs(context.Context) ([]gitrepo.KeptRef, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	return slices.Clone(c.g.Follow.Kept), nil
}

// MergedCommit is the commit MergeRemote makes.
const MergedCommit = "3333333333333333333333333333333333333333"

// MergeRemote moves the head to MergedCommit and makes the branch a fast-forward of it, as gitrepo does; Follow.Err
// makes it fail.
func (c *copyOf) MergeRemote(_ context.Context, head, remote string) (string, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	switch {
	case c.g.Follow.Err != nil:
		return "", c.g.Follow.Err
	case head != c.g.Head:
		return "", gitrepo.ErrHeadMoved
	case c.g.Remote != remote:
		return "", gitrepo.ErrRemoteMoved
	}
	c.g.ops = append(c.g.ops, "merge")
	c.g.Head, c.g.Remote, c.g.NotAncestor = MergedCommit, MergedCommit, false
	return MergedCommit, nil
}
