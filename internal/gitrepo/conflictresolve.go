package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Take names the content that resolves one unmerged path.
type Take string

const (
	TakeMine    Take = "mine"    // the branch that is checked out (stage 2)
	TakeTheirs  Take = "theirs"  // the branch that was merged in (stage 3)
	TakeWorking Take = "working" // the file as the working copy has it, free of conflict markers
)

var (
	// ErrNotMerge means the open operation is not a merge, the only one that can be continued here.
	ErrNotMerge = errors.New("only an open merge can be resolved")
	// ErrNotConflicted means the path is not one of the unmerged paths.
	ErrNotConflicted = errors.New("the path is not an unresolved conflict")
	// ErrConflictMarkers means the file still holds conflict markers.
	ErrConflictMarkers = errors.New("the file still has conflict markers")
)

// maxMarkerScan bounds the file that is read to look for conflict markers.
const maxMarkerScan = 32 << 20

// MergeHead returns the full commit id of MERGE_HEAD, the branch being merged in.
func (r *Repo) MergeHead(ctx context.Context) (string, error) {
	return r.revParse(ctx, "MERGE_HEAD^{commit}")
}

// openMerge checks that the working copy is in an open merge at exactly head and mergeHead, both full commit
// ids, and returns its conflict: ErrNoConflict when nothing is open, ErrNotMerge for another operation,
// ErrHeadMoved when HEAD differs and ErrConflictChanged when MERGE_HEAD does.
func (r *Repo) openMerge(ctx context.Context, head, mergeHead string) (Conflict, error) {
	if !hexRe.MatchString(head) || !hexRe.MatchString(mergeHead) {
		return Conflict{}, errors.New("commits must be full lowercase commit ids")
	}
	c, err := r.Conflict(ctx)
	if err != nil {
		return Conflict{}, err
	}
	switch {
	case !c.Open():
		return Conflict{}, ErrNoConflict
	case c.Operation != OpMerge:
		return Conflict{}, ErrNotMerge
	}
	if now, err := r.Head(ctx); err != nil {
		return Conflict{}, err
	} else if now != head {
		return Conflict{}, ErrHeadMoved
	}
	if now, err := r.MergeHead(ctx); err != nil {
		return Conflict{}, err
	} else if now != mergeHead {
		return Conflict{}, ErrConflictChanged
	}
	return c, nil
}

// ResolveConflict resolves the unmerged path of an open merge and stages the result. mine and theirs take that
// side exactly: its content, or the deletion of the path when that side has none (a file deleted by one side,
// or added by only the other). working stages the file as the working copy has it, or its absence as a
// deletion, and refuses a file that still has conflict markers (ErrConflictMarkers).
//
// head and mergeHead are the full commit ids the caller read the conflict at: ErrHeadMoved and
// ErrConflictChanged when either differs now, ErrNotMerge unless the open operation is a merge. path must be
// exactly one of the unmerged paths (ErrNotConflicted); nothing else changes.
func (r *Repo) ResolveConflict(ctx context.Context, head, mergeHead, path string, take Take) error {
	if err := checkRepoPath(path); err != nil {
		return err
	}
	c, err := r.openMerge(ctx, head, mergeHead)
	if err != nil {
		return err
	}
	if !slices.Contains(c.Paths, path) {
		return &PathError{path, ErrNotConflicted}
	}
	git := r.gitIn(ctx, nil)
	switch take {
	case TakeMine, TakeTheirs:
		return r.takeSide(ctx, git, path, take)
	case TakeWorking:
		return r.takeWorking(git, r.fullPath(path), path)
	}
	return errors.New("take must be mine, theirs or working")
}

func (r *Repo) fullPath(p string) string { return filepath.Join(r.dir, filepath.FromSlash(p)) }

// takeSide stages the content of one side. A side that does not have the path deletes it.
func (r *Repo) takeSide(ctx context.Context, git gitFunc, path string, take Take) error {
	stage, flag := "2", "--ours"
	if take == TakeTheirs {
		stage, flag = "3", "--theirs"
	}
	out, err := r.run(ctx, true, maxStdout, "--literal-pathspecs", "ls-files", "-u", "-z", "--", path)
	if err != nil {
		return fmt.Errorf("ls-files failed: %w", err)
	}
	has := false
	for _, e := range strings.Split(out, "\x00") {
		// "<mode> <id> <stage>\t<path>"
		if meta, _, ok := strings.Cut(e, "\t"); ok && strings.HasSuffix(meta, " "+stage) {
			has = true
		}
	}
	if !has {
		_, err = git("rm", "-f", "-q", "--", path)
		return err
	}
	if _, err := git("checkout", flag, "--", path); err != nil {
		return err
	}
	_, err = git("add", "--", path)
	return err
}

// takeWorking stages the working-copy file full, or its absence.
func (r *Repo) takeWorking(git gitFunc, full, path string) error {
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, os.ErrNotExist):
		_, err = git("rm", "-q", "--cached", "--", path)
		return err
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return &PathError{path, ErrNotRegular}
	case info.Size() > maxMarkerScan:
		return &PathError{path, ErrConflictMarkers} // too large to check, so it is not trusted
	}
	data, err := readCapped(full)
	if err != nil {
		return err
	}
	if hasConflictMarkers(data) {
		return &PathError{path, ErrConflictMarkers}
	}
	_, err = git("add", "--", path)
	return err
}

func readCapped(full string) ([]byte, error) {
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxMarkerScan+1))
}

// hasConflictMarkers reports a line that starts with one of the four marker runs, alone or followed by a space.
func hasConflictMarkers(data []byte) bool {
	for _, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSuffix(line, []byte("\r"))
		for _, m := range []string{"<<<<<<<", "=======", "|||||||", ">>>>>>>"} {
			if bytes.HasPrefix(line, []byte(m)) && (len(line) == len(m) || line[len(m)] == ' ') {
				return true
			}
		}
	}
	return false
}
