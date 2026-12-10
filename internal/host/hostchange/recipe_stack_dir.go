package hostchange

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// holdsOnlyStacks says the folder is a Git repository with nothing but folders in it (stacks and the folder of the
// list of routes), which is how qhost leaves it.
func holdsOnlyStacks(root string, entries []fs.DirEntry) bool {
	git := false
	for _, e := range entries {
		if !e.IsDir() {
			return false
		}
		if e.Name() == ".git" {
			git = true
		} else if e.Name() != routeListDir && !recipe.NamePattern.MatchString(e.Name()) {
			return false
		}
	}
	info, err := os.Lstat(filepath.Join(root, ".git"))
	return git && err == nil && info.IsDir()
}

// inspectDir refuses a stack folder that holds anything but what stays when a stack is removed: secrets.env and
// what the Stack step names in Keep; an empty one is used.
func (run *stackRun) inspectDir(name string) error {
	dir := recipe.StackDir(name)
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	if !info.IsDir() {
		return Refusef("%s exists and is not a folder; move it away, then try again", dir)
	}
	// These stay when a stack is removed, because they are data; a new install of the stack reuses them.
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, e := range entries {
			if e.Name() != secretsFile && !slices.Contains(run.keep, e.Name()) {
				err = errors.New("holds a file of its own")
			}
		}
	}
	if err != nil {
		return Refusef("%s exists and is not empty, so it belongs to a stack qhost does not lead; "+
			"move it away or remove it, then try again", dir)
	}
	run.dirExists = true
	return nil
}
