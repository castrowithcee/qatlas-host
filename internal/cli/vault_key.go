package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// machineKeyPath is where root keeps the machine key; tests replace it.
var machineKeyPath = hostvault.MachineKeyPath

// storeMachineKey writes the machine key for systemd to hand to the host service: below a folder only root enters
// (0700), as a file only root reads (0600), atomically and without following a link on the way or at the end.
func storeMachineKey(path, key string) error {
	vaultDir, parent := filepath.Dir(path), filepath.Dir(filepath.Dir(path))
	if err := os.Mkdir(parent, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	root, err := nofollow.Open(parent, "")
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.MkdirSub(filepath.Base(vaultDir), 0o700)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := os.Chmod(dir.Path(), 0o700); err != nil {
		return err
	}
	tmp, err := dir.CreateTemp("machine-key-*.tmp", 0o600)
	if err != nil {
		return err
	}
	name := filepath.Base(tmp.Name())
	_, werr := tmp.WriteString(key)
	if err := errors.Join(werr, tmp.Chmod(0o600), tmp.Sync(), tmp.Close()); err != nil {
		_ = dir.Remove(name)
		return err
	}
	if err := dir.Rename(name, filepath.Base(path)); err != nil {
		_ = dir.Remove(name)
		return err
	}
	return dir.Sync()
}

// removeMachineKey deletes the machine key; a missing one, or a missing folder, is as good.
func removeMachineKey(path string) error {
	root, err := nofollow.Open(filepath.Dir(filepath.Dir(path)), "")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Sub(filepath.Base(filepath.Dir(path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.Remove(filepath.Base(path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return dir.Sync()
}
