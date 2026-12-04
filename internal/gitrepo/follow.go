package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// KeptRefPrefix starts the refs that keep the local commits a branch left to follow its remote. Each follow gets
// a ref of its own, named by its time; refs are kept until someone deletes them by hand.
const KeptRefPrefix = "refs/qhost/kept/"

var (
	// ErrOperationOpen means a merge, rebase, cherry-pick or revert is open; it has to be aborted first.
	ErrOperationOpen = errors.New("a merge, rebase, cherry-pick or revert is open in the working copy; abort it first")
	// ErrNothingToFollow means the branch has no commit the remote lacks to leave behind, so a plain fast-forward
	// follows it.
	ErrNothingToFollow = errors.New("the branch has no commits the remote branch lacks")
	// ErrResetRefused means git would not move the branch, typically because a local change lies in its way.
	ErrResetRefused = errors.New("git refused to move the branch; a local change would be overwritten")
	// ErrNotOnRemote means the branch is not at the remote commit any more, so the follow cannot be taken back.
	ErrNotOnRemote = errors.New("the branch is not at the remote commit any more")
	// ErrNoSuchKept means a kept ref does not exist or is not a kept ref.
	ErrNoSuchKept = errors.New("there is no such kept ref")
	// ErrNothingToUndo means the branch has the kept commits already.
	ErrNothingToUndo = errors.New("the branch has the kept commits already")
)

var keptRefRe = regexp.MustCompile(`^refs/qhost/kept/[0-9]{8}T[0-9]{6}Z(-[0-9]{1,3})?$`)

// KeptRef is one ref of KeptRefs. Subject is foreign, unmasked text.
type KeptRef struct {
	Ref, Commit, Subject string
	Date                 time.Time
}

// checkNoOperation reports a merge, rebase, cherry-pick or revert that is open: git keeps their state in files
// of its directory.
func (r *Repo) checkNoOperation(ctx context.Context) error {
	out, err := r.run(ctx, true, maxErrorText, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	dir := strings.TrimSpace(out)
	for _, name := range []string{"MERGE_HEAD", "REBASE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return ErrOperationOpen
		}
	}
	return nil
}

// LocalCommits lists at most limit commits of HEAD that the commit remote, a full commit id, lacks, newest
// first, without paths; truncated says there are more.
func (r *Repo) LocalCommits(ctx context.Context, remote string, limit int) (commits []Commit, truncated bool, err error) {
	if !hexRe.MatchString(remote) || limit < 1 {
		return nil, false, errors.New("remote must be a full lowercase commit id and limit at least 1")
	}
	out, err := r.runIO(ctx, true, maxStdout+1, nil, ioOptions{truncate: true},
		"--literal-pathspecs", "log", "--no-show-signature", "--no-ext-diff", "--no-textconv", "--no-color", "-z",
		fmt.Sprintf("--max-count=%d", limit+1), "--format=%H%x00%an%x00%aI%x00%s", remote+"..HEAD", "--")
	if err != nil {
		return nil, false, fmt.Errorf("log failed: %w", err)
	}
	commits = parseLog(strings.Split(out, "\x00"), len(out) > maxStdout)
	if len(commits) > limit {
		commits, truncated = commits[:limit], true
	}
	return commits, truncated || len(out) > maxStdout, nil
}

// FollowRemote leaves the local commits and follows the remote: it saves HEAD under a new ref of its own below
// KeptRefPrefix and returns its name, then moves the branch to remote with git reset --keep. Local changes that
// are not committed stay; git refuses when one lies in the way (ErrResetRefused) and the ref is removed again.
// expectHead and remote, full commit ids, are what the caller was shown: another head is ErrHeadMoved, another
// remote-tracking commit ErrRemoteMoved. A branch that is at or behind the remote is ErrNothingToFollow, an open
// merge, rebase or cherry-pick ErrOperationOpen. Nothing is fetched.
func (r *Repo) FollowRemote(ctx context.Context, expectHead, remote string) (string, error) {
	if !hexRe.MatchString(expectHead) || !hexRe.MatchString(remote) {
		return "", errors.New("commits must be full lowercase commit ids")
	}
	if err := r.checkNoOperation(ctx); err != nil {
		return "", err
	}
	head, err := r.Head(ctx)
	if err != nil {
		return "", err
	}
	if head != expectHead {
		return "", ErrHeadMoved
	}
	base, err := r.RemoteHead(ctx)
	if err != nil {
		return "", err
	}
	if base != remote {
		return "", ErrRemoteMoved
	}
	if ok, err := r.IsAncestor(ctx, head, remote); err != nil {
		return "", err
	} else if ok {
		return "", ErrNothingToFollow
	}
	ref, err := r.keep(ctx, head)
	if err != nil {
		return "", err
	}
	if _, err := r.run(ctx, true, maxErrorText, "reset", "--keep", "--quiet", remote, "--"); err != nil {
		_, _ = r.run(ctx, true, maxErrorText, "update-ref", "-d", ref, head)
		return "", fmt.Errorf("%w: %w", ErrResetRefused, err)
	}
	return ref, nil
}

// keep points a new ref below KeptRefPrefix at commit. The name is the UTC time to the second; a second follow
// within the same second gets a numbered suffix. The empty old value makes git refuse to overwrite a ref.
func (r *Repo) keep(ctx context.Context, commit string) (string, error) {
	base := KeptRefPrefix + time.Now().UTC().Format("20060102T150405Z")
	for n := 1; n < 1000; n++ {
		ref := base
		if n > 1 {
			ref = fmt.Sprintf("%s-%d", base, n)
		}
		if _, err := r.revParse(ctx, ref); err == nil {
			continue
		}
		if _, err := r.run(ctx, true, maxErrorText, "update-ref", ref, commit, ""); err != nil {
			return "", fmt.Errorf("save the local commits failed: %w", err)
		}
		return ref, nil
	}
	return "", errors.New("save the local commits failed: too many refs in one second")
}

// UndoFollow moves the branch back to the commit kept under ref and leaves the ref in place. It only works while
// the branch is still at expectHead, a full commit id, and that is still the remote-tracking commit, so no
// commit that arrived since is dropped from the branch. Uncommitted changes stay, and git refuses when one lies
// in the way (ErrResetRefused).
func (r *Repo) UndoFollow(ctx context.Context, ref, expectHead string) error {
	if !keptRefRe.MatchString(ref) {
		return ErrNoSuchKept
	}
	if !hexRe.MatchString(expectHead) {
		return errors.New("commit must be a full lowercase commit id")
	}
	if err := r.checkNoOperation(ctx); err != nil {
		return err
	}
	kept, err := r.revParse(ctx, ref+"^{commit}")
	if err != nil {
		return ErrNoSuchKept
	}
	head, err := r.Head(ctx)
	if err != nil {
		return err
	}
	if head != expectHead {
		return ErrHeadMoved
	}
	if base, err := r.RemoteHead(ctx); err != nil || base != head {
		return errors.Join(ErrNotOnRemote, err)
	}
	if ok, err := r.IsAncestor(ctx, kept, head); err != nil {
		return err
	} else if ok {
		return ErrNothingToUndo
	}
	if _, err := r.run(ctx, true, maxErrorText, "reset", "--keep", "--quiet", kept, "--"); err != nil {
		return fmt.Errorf("%w: %w", ErrResetRefused, err)
	}
	return nil
}

// KeptRefs lists the refs below KeptRefPrefix, newest first.
func (r *Repo) KeptRefs(ctx context.Context) ([]KeptRef, error) {
	out, err := r.run(ctx, true, maxStdout, "for-each-ref", "--sort=-refname",
		"--format=%(refname)%00%(objectname)%00%(authordate:iso-strict)%00%(contents:subject)", KeptRefPrefix)
	if err != nil {
		return nil, fmt.Errorf("for-each-ref failed: %w", err)
	}
	var refs []KeptRef
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(line, "\x00", 4)
		if len(f) != 4 || !keptRefRe.MatchString(f[0]) || !hexRe.MatchString(f[1]) {
			continue
		}
		date, _ := time.Parse(time.RFC3339, f[2])
		refs = append(refs, KeptRef{Ref: f[0], Commit: f[1], Date: date, Subject: f[3]})
	}
	return refs, nil
}
