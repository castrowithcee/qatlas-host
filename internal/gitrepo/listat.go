package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// TreeFile is one entry of FilesAt. Regular is false for a link and for a nested repository.
type TreeFile struct {
	Path    string
	Size    int64
	Regular bool
}

// FilesAt lists every file of the commit, a full commit id, with its size, in the order of git. Unlike
// TrackedFiles it reads the commit, not the index, so it fits a commit that is not checked out. It runs nothing
// of the repository and does not touch the working copy.
func (r *Repo) FilesAt(ctx context.Context, commit string) ([]TreeFile, error) {
	if !hexRe.MatchString(commit) {
		return nil, errors.New("the commit must be a full lowercase commit id")
	}
	out, err := r.run(ctx, true, maxStdout, "ls-tree", "-r", "-l", "-z", "--full-tree", commit)
	if err != nil {
		return nil, fmt.Errorf("ls-tree failed: %w", err)
	}
	var files []TreeFile
	for _, rec := range strings.Split(out, "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		// <mode> <type> <object> <size>, the size "-" for an entry that is no blob
		f := strings.Fields(meta)
		if !ok || len(f) != 4 {
			continue
		}
		size, err := strconv.ParseInt(f[3], 10, 64)
		files = append(files, TreeFile{Path: path, Size: size,
			Regular: err == nil && f[1] == "blob" && (f[0] == "100644" || f[0] == "100755")})
	}
	return files, nil
}
