package dbdump

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// dropDirs are the folders next to each other in the state folder that hold a folder per stack.
func (s Store) dropDirs() []string {
	return []string{s.Dir, filepath.Join(filepath.Dir(s.Dir), StageDirName)}
}

// Holds tells whether the stack has a dump, or a dump a restore left to load.
func (s Store) Holds(stack string) (bool, error) {
	for _, dir := range s.dropDirs() {
		found, err := inDir(dir, stack, func(*nofollow.Dir) error { return nil })
		if found || err != nil {
			return found, err
		}
	}
	return false, nil
}

// Drop deletes the dumps of the stack. The result of the last run stays.
func (s Store) Drop(stack string) error {
	var errs []error
	for _, dir := range s.dropDirs() {
		_, err := inDir(dir, stack, func(d *nofollow.Dir) error { return d.RemoveAll(stack) })
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// inDir runs fn on the folder dir when it has an entry for the stack.
func inDir(dir, stack string, fn func(*nofollow.Dir) error) (found bool, err error) {
	if !ValidStack(stack) {
		return false, errors.New("the stack name cannot name a folder of the store")
	}
	d, err := nofollow.Open(filepath.Dir(dir), filepath.Base(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer d.Close()
	if _, err := d.Lstat(stack); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, fn(d)
}
