package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The operations a person can leave open in a working copy. OpNone is unmerged paths with no operation,
// which is what a conflicting stash pop leaves.
const (
	OpNone       = ""
	OpMerge      = "merge"
	OpCherryPick = "cherry-pick"
	OpRevert     = "revert"
	OpRebase     = "rebase"
	OpAm         = "am"
)

// ErrNoConflict means the working copy has no open operation and no unmerged path.
var ErrNoConflict = errors.New("the working copy has no open merge, rebase or other operation")

// ErrConflictChanged means the conflict is no longer the one the caller looked at.
var ErrConflictChanged = errors.New("the conflict changed since it was read")

// Conflict is an open operation, the unmerged paths, or both. The zero value means there is none.
type Conflict struct {
	Operation string   // one of the Op constants
	Paths     []string // unmerged paths, sorted
}

// Open reports whether there is anything to abort.
func (c Conflict) Open() bool { return c.Operation != OpNone || len(c.Paths) > 0 }

// operationMarkers lists, in order of precedence, the state path git keeps for each operation. A rebase
// replays commits and so may also leave a cherry-pick marker; it must win.
var operationMarkers = []struct{ op, path string }{
	{OpRebase, "rebase-merge"},
	{OpRebase, "rebase-apply"}, // am keeps the same folder, told apart by its "applying" file
	{OpMerge, "MERGE_HEAD"},
	{OpCherryPick, "CHERRY_PICK_HEAD"},
	{OpRevert, "REVERT_HEAD"},
}

// gitPathExists asks git where its state file name lives, so a linked work tree or a separate git directory
// is found too, and reports whether it exists.
func (r *Repo) gitPathExists(ctx context.Context, name string) (bool, string, error) {
	out, err := r.run(ctx, true, maxErrorText, "rev-parse", "--git-path", name)
	if err != nil {
		return false, "", fmt.Errorf("rev-parse failed: %w", err)
	}
	p := strings.TrimSpace(out)
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.dir, p)
	}
	_, err = os.Lstat(p)
	return err == nil, p, nil
}

// Conflict returns the operation left open in the working copy and its unmerged paths. A repository in a
// clean state gives the zero Conflict.
func (r *Repo) Conflict(ctx context.Context) (Conflict, error) {
	var c Conflict
	for _, m := range operationMarkers {
		ok, p, err := r.gitPathExists(ctx, m.path)
		if err != nil {
			return Conflict{}, err
		}
		if !ok {
			continue
		}
		c.Operation = m.op
		if m.path == "rebase-apply" {
			if _, err := os.Lstat(filepath.Join(p, "applying")); err == nil {
				c.Operation = OpAm
			}
		}
		break
	}
	changes, err := r.Status(ctx)
	if err != nil {
		return Conflict{}, err
	}
	for _, ch := range changes {
		if isUnmerged(ch.Code) {
			c.Paths = append(c.Paths, ch.Path)
		}
	}
	slices.Sort(c.Paths)
	return c, nil
}

// AbortConflict takes the working copy back to its state before the open operation: the operation's own
// --abort, or, with unmerged paths and no operation, a restore of just those paths from HEAD. Untracked and
// ignored files are never touched, and a stash stays. It fails with ErrNoConflict when nothing is open and
// with ErrConflictChanged unless the conflict now equals expect, so a preview read earlier is never confirmed
// against a different state.
func (r *Repo) AbortConflict(ctx context.Context, expect Conflict) error {
	c, err := r.Conflict(ctx)
	if err != nil {
		return err
	}
	if !c.Open() {
		return ErrNoConflict
	}
	if c.Operation != expect.Operation || !slices.Equal(c.Paths, expect.Paths) {
		return ErrConflictChanged
	}
	if c.Operation != OpNone {
		if _, err := r.run(ctx, true, maxStdout, c.Operation, "--abort"); err != nil {
			return fmt.Errorf("%s --abort failed: %w", c.Operation, err)
		}
		return nil
	}
	var restore, drop []string
	for _, p := range c.Paths {
		// a path the stash added is not in HEAD and has nothing to restore
		if _, err := r.run(ctx, true, maxErrorText, "--literal-pathspecs", "cat-file", "-e", "HEAD:"+p); err != nil {
			drop = append(drop, p)
		} else {
			restore = append(restore, p)
		}
	}
	for _, step := range []struct {
		args  []string
		paths []string
	}{
		{[]string{"restore", "--source=HEAD", "--staged", "--worktree"}, restore},
		{[]string{"rm", "-f", "-q"}, drop},
	} {
		if len(step.paths) == 0 {
			continue
		}
		args := append([]string{"--literal-pathspecs"}, step.args...)
		if _, err := r.run(ctx, true, maxStdout, append(append(args, "--"), step.paths...)...); err != nil {
			return fmt.Errorf("%s failed: %w", step.args[0], err)
		}
	}
	return nil
}
