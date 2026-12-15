package backup

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// Purge deletes every backup of the stack, also incomplete ones and those of a format this version does not read,
// for a stack that is removed. No link is followed, and a stack without backups is no error.
func (m *Manager) Purge(stack string) error {
	sd, err := m.stackDir(stack)
	if err != nil {
		return err
	}
	root, err := nofollow.Open(m.Root, "")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(filepath.Base(sd))
}
