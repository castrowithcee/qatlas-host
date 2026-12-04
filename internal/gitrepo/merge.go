package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// maxConflictFiles bounds the conflict files a MergeConflictError lists.
const maxConflictFiles = 20

// mergeMessage is the message of the commit MergeRemote makes.
const mergeMessage = "Merge the remote branch into the local commits"

var (
	// ErrGitTooOld means git cannot merge without a working copy (git merge-tree --write-tree needs 2.38).
	ErrGitTooOld = errors.New("git is older than 2.38 and cannot merge without a working copy; use 'sudo qhost source follow-remote <id|path>' instead")
	// ErrNothingToMerge means the branch contains the remote branch already, so there is nothing to merge.
	ErrNothingToMerge = errors.New("the branch contains the remote branch already")
	// ErrMergedNotFollowed means the merge is pushed, but the branch could not follow it because a local change
	// that is not committed lies in the way; the poll follows it once the change is gone.
	ErrMergedNotFollowed = errors.New("the merge is pushed, but the branch could not follow it; a local change would be overwritten")
)

// MergeConflictError means the two sides change the same files differently. Files are foreign paths, at most
// maxConflictFiles; More says there are others.
type MergeConflictError struct {
	Files []string
	More  bool
}

func (e *MergeConflictError) Error() string {
	return fmt.Sprintf("the merge conflicts in %d file(s); nothing was changed", len(e.Files))
}

// testGitVersion replaces the output of git --version; only this package's tests set it.
var testGitVersion string

var gitVersionRe = regexp.MustCompile(`^git version (\d+)\.(\d+)`)

// checkMergeTree refuses a git older than 2.38. The version comes from git itself; tests may set one.
func (r *Repo) checkMergeTree(ctx context.Context) error {
	text := testGitVersion
	if text == "" {
		out, err := r.run(ctx, false, maxErrorText, "--version")
		if err != nil {
			return err
		}
		text = out
	}
	m := gitVersionRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return ErrGitTooOld
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < 2 || major == 2 && minor < 38 {
		return ErrGitTooOld
	}
	return nil
}

// MergeRemote merges the remote commit into the branch without touching the working copy: git merge-tree builds
// the merged tree, a commit with HEAD and remote as its parents (in that order) holds it, every commit that is
// not on the remote branch is scanned for secrets (also the local parents), and the commit is pushed as a plain
// fast-forward. Then the branch moves to it with git reset --keep, so changes that are not committed stay. It
// returns the merge commit.
//
// expectHead and remote, full commit ids, are what the caller was shown: another head is ErrHeadMoved, another
// remote-tracking commit ErrRemoteMoved. A conflict is a *MergeConflictError and nothing is changed except
// unreferenced objects; a secret is a *SecretsError and nothing is pushed. A branch that holds the remote
// already is ErrNothingToMerge, one that is a plain fast-forward of the remote's side ErrNothingToFollow, an
// open merge, rebase or cherry-pick ErrOperationOpen, a git before 2.38 ErrGitTooOld. If the push succeeded but
// the branch cannot follow, the commit is returned with ErrMergedNotFollowed.
func (r *Repo) MergeRemote(ctx context.Context, expectHead, remote string) (string, error) {
	branch, head, err := r.checkMergeBinding(ctx, expectHead, remote)
	if err != nil {
		return "", err
	}
	commit, err := r.mergeCommit(ctx, head, remote)
	if err != nil {
		return "", err
	}
	if err := r.publishMerge(ctx, branch, commit, remote); err != nil {
		return "", err
	}
	if _, err := r.run(ctx, true, maxErrorText, "reset", "--keep", "--quiet", commit, "--"); err != nil {
		return commit, fmt.Errorf("%w: %w", ErrMergedNotFollowed, err)
	}
	return commit, nil
}

// checkMergeBinding runs the checks that come before anything is built and returns the branch and HEAD.
func (r *Repo) checkMergeBinding(ctx context.Context, expectHead, remote string) (branch, head string, err error) {
	if !hexRe.MatchString(expectHead) || !hexRe.MatchString(remote) {
		return "", "", errors.New("commits must be full lowercase commit ids")
	}
	if err := r.needRemoteMode(); err != nil {
		return "", "", err
	}
	if err := r.checkMergeTree(ctx); err != nil {
		return "", "", err
	}
	if err := r.checkNoOperation(ctx); err != nil {
		return "", "", err
	}
	if branch, err = r.branch(ctx); err != nil {
		return "", "", err
	}
	if head, err = r.Head(ctx); err != nil {
		return "", "", err
	}
	if head != expectHead {
		return "", "", ErrHeadMoved
	}
	if base, err := r.RemoteHead(ctx); err != nil {
		return "", "", err
	} else if base != remote {
		return "", "", ErrRemoteMoved
	}
	for _, c := range []struct {
		a, b string
		err  error
	}{{head, remote, ErrNothingToFollow}, {remote, head, ErrNothingToMerge}} {
		if ok, err := r.IsAncestor(ctx, c.a, c.b); err != nil {
			return "", "", err
		} else if ok {
			return "", "", c.err
		}
	}
	return branch, head, nil
}

// publishMerge scans every unpublished commit, the local parents included, and pushes commit as a fast-forward.
func (r *Repo) publishMerge(ctx context.Context, branch, commit, remote string) error {
	if err := r.scanUnpublished(ctx, branch, commit); err != nil {
		return err
	}
	// The scan read the remote branch again: a commit that arrived meanwhile is not in the merge.
	if base, err := r.RemoteHead(ctx); err != nil {
		return err
	} else if base != remote {
		return ErrRemoteMoved
	}
	err := r.Push(ctx, commit)
	var refused *RemoteRejectedError
	if err != nil && !errors.Is(err, ErrPushRejected) && !errors.As(err, &refused) && r.landed(ctx, commit) {
		// The push may fail after the remote took the commit; the remote branch is what counts.
		return nil
	}
	return err
}

// mergeCommit builds the merge of head and remote with git merge-tree and returns the commit that holds its tree.
// git merge-tree exits with 1 on a conflict and then lists the conflicted files after the tree id.
func (r *Repo) mergeCommit(ctx context.Context, head, remote string) (string, error) {
	out, err := r.run(ctx, true, maxStdout, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", head, remote)
	var failure *runFailure
	if errors.As(err, &failure) && failure.code == 1 {
		parts := strings.Split(failure.stdout, "\x00")
		conflict := &MergeConflictError{}
		for _, p := range parts[min(1, len(parts)):] {
			switch {
			case p == "":
			case len(conflict.Files) == maxConflictFiles:
				conflict.More = true
			default:
				conflict.Files = append(conflict.Files, p)
			}
		}
		return "", conflict
	}
	if err != nil {
		return "", fmt.Errorf("merge-tree failed: %w", err)
	}
	tree := strings.TrimRight(strings.SplitN(out, "\x00", 2)[0], "\n")
	if !hexRe.MatchString(tree) {
		return "", errors.New("merge-tree returned no tree id")
	}
	commit, err := r.gitIn(ctx, identityEnv())("commit-tree", tree, "-p", head, "-p", remote, "-m", mergeMessage)
	if err != nil {
		return "", err
	}
	if !hexRe.MatchString(commit) {
		return "", errors.New("commit-tree returned no commit id")
	}
	return commit, nil
}
