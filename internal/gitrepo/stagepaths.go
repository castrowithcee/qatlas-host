package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// stagePaths puts the files as they are in the working copy into the index of env and takes those that are gone out of
// it, with one git for all contents and one for the index.
func (r *Repo) stagePaths(ctx context.Context, git gitFunc, env []string, head string, paths []string) error {
	modes := make([]string, len(paths)) // empty for a file that is gone
	ids := make([]string, len(paths))
	var lines []int // the paths git can read one per line
	for i, p := range paths {
		info, err := os.Lstat(filepath.Join(r.dir, filepath.FromSlash(p)))
		switch {
		case errors.Is(err, os.ErrNotExist):
			ids[i] = strings.Repeat("0", len(head))
			continue
		case err != nil:
			return err
		case !info.Mode().IsRegular():
			return fmt.Errorf("%w: %s", ErrNotRegular, p)
		}
		if modes[i] = "100644"; info.Mode()&0o111 != 0 {
			modes[i] = "100755"
		}
		// --no-filters: the bytes are stored as the file has them, whatever the attributes say.
		if !strings.ContainsAny(p, "\n\r\"") {
			lines = append(lines, i)
		} else if ids[i], err = git("hash-object", "-w", "--no-filters", "--", p); err != nil {
			return err
		}
	}
	if err := r.hashLines(ctx, env, paths, lines, ids); err != nil {
		return err
	}
	var in strings.Builder
	for i, p := range paths {
		mode := modes[i]
		if mode == "" {
			mode = "0"
		}
		fmt.Fprintf(&in, "%s %s\t%s\x00", mode, ids[i], p)
	}
	if _, err := r.runIO(ctx, true, maxErrorText, env, ioOptions{stdin: strings.NewReader(in.String())}, "update-index", "-z", "--index-info"); err != nil {
		return fmt.Errorf("update-index failed: %w", err)
	}
	return nil
}

// hashLines stores the contents of the paths at lines and puts their object ids into ids.
func (r *Repo) hashLines(ctx context.Context, env, paths []string, lines []int, ids []string) error {
	if len(lines) == 0 {
		return nil
	}
	var in strings.Builder
	for _, i := range lines {
		in.WriteString(paths[i] + "\n")
	}
	out, err := r.runIO(ctx, true, maxStdout, env, ioOptions{stdin: strings.NewReader(in.String())}, "hash-object", "-w", "--no-filters", "--stdin-paths")
	if err != nil {
		return fmt.Errorf("hash-object failed: %w", err)
	}
	got := strings.Fields(out)
	if len(got) != len(lines) {
		return errors.New("hash-object gave another number of files than it was asked for")
	}
	for j, i := range lines {
		ids[i] = got[j]
	}
	return nil
}
