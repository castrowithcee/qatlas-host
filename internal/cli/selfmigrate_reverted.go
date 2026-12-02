package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// takenBack is where the mark of a run of 'update migrate' that was taken back lies for this program below root: an
// empty file beside the log of the transitions. An update of a release before the kit step keeps the new program
// after such a run and restarts the services, so the start step refuses while the mark of its own version is there,
// until a later 'update migrate' goes forward. A program that the kit put back has another version and does not see
// the mark.
func takenBack(root string) string {
	return filepath.Join(root, filepath.Dir(transitionLog), "taken-back-"+strings.ReplaceAll(version, "/", "_"))
}

func markTakenBack(root string) error {
	p := takenBack(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

func clearTakenBack(root string) error {
	if err := os.Remove(takenBack(root)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func isTakenBack(root string) bool {
	_, err := os.Lstat(takenBack(root))
	return err == nil
}
