package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// MaxBoundFileBytes is the largest file BindChanges hashes; a larger one is refused with ErrTooLarge.
const MaxBoundFileBytes = 16 << 20

var (
	// ErrTooLarge means a file is too large to be bound to a proposal.
	ErrTooLarge = errors.New("the file is too large to be bound")
	// ErrBindingChanged means the head or a file is not as it was when the binding was made.
	ErrBindingChanged = errors.New("the stack folder changed since the proposal was submitted")
)

// ChangeBinding is the state of a set of local changes at one moment: the head of the working copy and, per
// path, a hash of the kind, the executable bit and the content of the file as it is now ("deleted" for a
// deletion). It holds no content.
type ChangeBinding struct {
	Head   string
	Hashes map[string]string
}

// BindChanges checks rels like CommitChanges (commit) or Discard would, without changing anything, and returns
// their binding. It reads files as the service: only regular files inside the stack folder, no link is
// followed, at most MaxBoundFileBytes each. For a commit a symbolic link, an unresolved merge and a file the
// host keeps out of every commit are refused as CommitPaths refuses them. It reaches no network.
func (e *Engine) BindChanges(ctx context.Context, rels []string, commit bool) (ChangeBinding, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return ChangeBinding{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return ChangeBinding{}, err
	}
	defer e.lock.Unlock()
	all, list, err := e.countedAll(ctx, b)
	if err != nil {
		return ChangeBinding{}, err
	}
	if commit {
		if _, _, err := e.confirmed(all, list, rels, false); err != nil {
			return ChangeBinding{}, err
		}
	}
	out := ChangeBinding{Hashes: map[string]string{}}
	for _, rel := range rels {
		c, err := find(all, rel)
		if err != nil {
			return ChangeBinding{}, &gitrepo.PathError{Path: rel, Err: err}
		}
		if gitrepo.IsUnmerged(c.Code) {
			return ChangeBinding{}, &gitrepo.PathError{Path: rel, Err: gitrepo.ErrUnmerged}
		}
		if _, _, own := gitrepo.ChangeOwner(c.Change, list); commit && own {
			return ChangeBinding{}, &gitrepo.PathError{Path: rel, Err: gitrepo.ErrExcluded}
		}
		if out.Hashes[rel], err = hashChange(b.Dir, rel, kindOf(c.Code), commit); err != nil {
			return ChangeBinding{}, &gitrepo.PathError{Path: rel, Err: err}
		}
	}
	if out.Head, err = b.Copy.Head(ctx); err != nil {
		return ChangeBinding{}, err
	}
	return out, nil
}

// VerifyChanges binds rels again and returns ErrBindingChanged unless the result is want. The error of a path
// that no longer passes is the one BindChanges gives. Nothing is changed.
func (e *Engine) VerifyChanges(ctx context.Context, rels []string, commit bool, want ChangeBinding) error {
	now, err := e.BindChanges(ctx, rels, commit)
	if err != nil {
		return err
	}
	if now.Head != want.Head || len(now.Hashes) != len(want.Hashes) {
		return ErrBindingChanged
	}
	for p, h := range now.Hashes {
		if want.Hashes[p] != h {
			return ErrBindingChanged
		}
	}
	return nil
}

// hashChange hashes the file at rel below dir without following a link: a link in a parent folder is refused,
// and a link at the path is hashed by its target text (for a discard) or refused (for a commit).
func hashChange(dir, rel, kind string, commit bool) (string, error) {
	h := sha256.New()
	h.Write([]byte(kind + "\n"))
	if kind == ChangeDeleted {
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	full := dir
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		full = filepath.Join(full, part)
		fi, err := os.Lstat(full)
		if err != nil {
			return "", ErrNotChanged
		}
		last := i == len(parts)-1
		switch {
		case fi.Mode()&os.ModeSymlink != 0 && last && !commit:
			target, err := os.Readlink(full)
			if err != nil {
				return "", ErrNotChanged
			}
			_, _ = io.WriteString(h, "link\n"+target)
		case fi.Mode()&os.ModeSymlink != 0, !last && !fi.IsDir():
			return "", gitrepo.ErrNotRegular
		case !last:
		case !fi.Mode().IsRegular():
			return "", gitrepo.ErrNotRegular
		case fi.Size() > MaxBoundFileBytes:
			return "", ErrTooLarge
		default:
			if err := hashFile(h, dir, full, fi.Mode()&0o111 != 0); err != nil {
				return "", err
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// hashFile adds the executable bit and the content to h, reading at most MaxBoundFileBytes. The opened file must
// still lie at path below dir: a parent folder swapped for a link after the checks of hashChange is refused.
func hashFile(h io.Writer, dir, path string, exec bool) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return gitrepo.ErrNotRegular
	}
	defer f.Close()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ErrNotChanged
	}
	rel, err := filepath.Rel(dir, path)
	if opened, lerr := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", f.Fd())); err != nil || lerr != nil || opened != filepath.Join(real, rel) {
		return gitrepo.ErrNotRegular
	}
	_, _ = fmt.Fprintf(h, "file\nexec=%t\n", exec)
	n, err := io.Copy(h, io.LimitReader(f, MaxBoundFileBytes+1))
	if err != nil {
		return ErrNotChanged
	}
	if n > MaxBoundFileBytes {
		return ErrTooLarge
	}
	return nil
}
