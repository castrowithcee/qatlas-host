package gitrepo

import (
	"context"
	"fmt"
	"strings"
)

// InitEmpty turns the folder dir, which has no .git, into a repository without a remote: branch main, the same
// sharing as Init, and a first commit by qhost over an empty tree. Nothing in the folder is created or changed
// except .git; if a step fails after .git was created, InitEmpty removes it again. It returns the id of the
// commit.
func InitEmpty(ctx context.Context, cfg Config, dir string) (string, error) {
	r, err := Open(cfg, dir)
	if err != nil {
		return "", err
	}
	if err := r.claimForInit(); err != nil {
		return "", err
	}
	commit, err := r.initIn(ctx, nil, IgnorePlan{}, emptyCommitMessage)
	if err != nil {
		_ = r.removeGit()
		return "", err
	}
	return commit, nil
}

// treeEmpty reports whether the tree holds no entry.
func (r *Repo) treeEmpty(ctx context.Context, tree string) (bool, error) {
	out, err := r.run(ctx, true, maxStdout, "ls-tree", "--name-only", tree)
	if err != nil {
		return false, fmt.Errorf("ls-tree failed: %w", err)
	}
	return strings.TrimSpace(out) == "", nil
}

// compareHost compares the remote with HEAD like compare does. A host whose tree is empty counts as equal to a
// remote that has files: the repository follows the remote and never replaces its files with an empty state.
func (r *Repo) compareHost(ctx context.Context, url, branch string) (Comparison, error) {
	cmp, err := r.compare(ctx, url, branch, nil)
	if err != nil || cmp.State != RemoteDifferent {
		return cmp, err
	}
	tree, err := r.revParse(ctx, "HEAD^{tree}")
	if err != nil {
		return Comparison{}, err
	}
	empty, err := r.treeEmpty(ctx, tree)
	if err != nil || !empty {
		return cmp, err
	}
	return Comparison{State: RemoteEqual, Branch: cmp.Branch, Commit: cmp.Commit}, nil
}

// headMayMove checks that the branch can move to a commit with the tree: HEAD has that tree or an empty one
// (fromEmpty). Any other tree is ErrTreeMismatch.
func (r *Repo) headMayMove(ctx context.Context, tree string) (fromEmpty bool, err error) {
	headTree, err := r.revParse(ctx, "HEAD^{tree}")
	if err != nil || headTree == tree {
		return false, err
	}
	if fromEmpty, err = r.treeEmpty(ctx, headTree); err != nil || fromEmpty {
		return fromEmpty, err
	}
	return false, ErrTreeMismatch
}

// followBranch moves the checked-out branch from head to commit. With fromEmpty, head has an empty tree and
// commit does not: the files of commit are checked out too, and git stops, moving nothing, where a file of the
// folder is in the way.
func (r *Repo) followBranch(ctx context.Context, branch, commit, head string, fromEmpty bool) error {
	args := []string{"update-ref", "-m", "qhost: follow the remote", "refs/heads/" + branch, commit, head}
	if fromEmpty {
		args = []string{"reset", "--keep", "--quiet", commit}
	}
	if _, err := r.run(ctx, true, maxErrorText, args...); err != nil {
		return fmt.Errorf("move the branch failed: %w", err)
	}
	return nil
}
