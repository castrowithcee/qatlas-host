package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// FolderSince is a top-level folder and the full id of the commit it is compared with.
type FolderSince struct{ Folder, Commit string }

// ChangedSince tells for each of the folders whether it differs between its commit and to, the way ChangedFolders
// does, with one git for all of them. A folder it says nothing about has to be asked for with ChangedFolders: the root
// stack, a name git would read as two lines, and one whose commit the repository does not have.
func (r *Repo) ChangedSince(ctx context.Context, to string, folders []FolderSince) (map[FolderSince]bool, error) {
	if !hexRe.MatchString(to) {
		return nil, errors.New("commits must be full lowercase commit ids")
	}
	var in strings.Builder
	var asked []FolderSince
	fmt.Fprintf(&in, "%s^{commit}\n", to)
	for _, f := range folders {
		if !hexRe.MatchString(f.Commit) {
			return nil, errors.New("commits must be full lowercase commit ids")
		}
		if f.Folder == RootStack || strings.ContainsAny(f.Folder, "\n/") {
			continue
		}
		asked = append(asked, f)
		fmt.Fprintf(&in, "%s^{commit}\n%s:%s\n%s:%s\n", f.Commit, f.Commit, f.Folder, to, f.Folder)
	}
	out, err := r.runIO(ctx, true, maxStdout, nil, ioOptions{stdin: strings.NewReader(in.String())},
		"cat-file", "--batch-check=%(objecttype) %(objectname)")
	if err != nil {
		return nil, fmt.Errorf("compare folders failed: %w", err)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 1+3*len(asked) || !strings.HasPrefix(lines[0], "commit ") {
		return nil, errors.New("compare folders failed: git gave an unexpected answer")
	}
	res := make(map[FolderSince]bool, len(asked))
	for i, f := range asked {
		a := lines[1+3*i:]
		if strings.HasPrefix(a[0], "commit ") {
			res[f] = treeOf(a[1]) != treeOf(a[2])
		}
	}
	return res, nil
}

// treeOf is the tree a line of cat-file names, empty for a folder the commit does not have.
func treeOf(line string) string {
	id, ok := strings.CutPrefix(line, "tree ")
	if !ok || !hexRe.MatchString(id) {
		return ""
	}
	return id
}
