package gitrepo

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Unfit is why CommitPaths would refuse a changed path for what lies in the working copy now.
type Unfit int

const (
	// UnfitNotRegular is a path that is neither a regular file nor deleted (ErrNotRegular).
	UnfitNotRegular Unfit = iota + 1
	// UnfitSecret is a file that looks like a secret by the rules of ScanPush (*SecretsError).
	UnfitSecret
)

// UnfitPaths judges each of paths as CommitPaths would, without building a commit, and returns those it would
// refuse. Secret-like files only count with a remote, because only a push is scanned. No link is followed, and
// nothing of a content is returned.
func (r *Repo) UnfitPaths(paths []string) (map[string]Unfit, error) {
	out := map[string]Unfit{}
	for _, p := range paths {
		if err := checkRepoPath(p); err != nil {
			out[p] = UnfitNotRegular // such as an embedded repository, which git lists as a folder
			continue
		}
		u, err := r.unfit(p)
		if err != nil {
			return nil, fmt.Errorf("examine %s: %w", p, err)
		}
		if u != 0 {
			out[p] = u
		}
	}
	return out, nil
}

func (r *Repo) unfit(p string) (Unfit, error) {
	parent := path.Dir(p)
	if parent == "." {
		parent = ""
	}
	dir, err := nofollow.Open(filepath.Clean(r.dir), parent)
	if err != nil {
		return 0, unlessGone(err)
	}
	defer dir.Close()
	name := path.Base(p)
	info, err := dir.Lstat(name)
	switch {
	case err != nil:
		return 0, unlessGone(err)
	case !info.Mode.IsRegular():
		return UnfitNotRegular, nil
	case r.cfg.Local:
		return 0, nil
	case name == stacks.SecretsFile:
		return UnfitSecret, nil
	}
	return secretLike(dir, name)
}

// unlessGone drops the error of a path that is deleted, also because a folder of it became a link or a file.
func unlessGone(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, nofollow.ErrLink) || errors.Is(err, unix.ENOTDIR) {
		return nil
	}
	return err
}

// secretLike examines the content of a regular file as ScanPush examines the blob of a commit.
func secretLike(dir *nofollow.Dir, name string) (Unfit, error) {
	f, err := dir.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return 0, unlessGone(err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, ScanBlobLimit))
	if err != nil {
		return 0, err
	}
	if found := examine(data); found.privateKey || found.envSecret && isEnvName(name) {
		return UnfitSecret, nil
	}
	return 0, nil
}
