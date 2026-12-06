package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// machineKeyDropIn is the drop-in that makes systemd hand the machine key to the host service; tests replace it.
var machineKeyDropIn = hostvault.DropInPath

// storeMachineKeyDropIn writes the drop-in (0644, as root) atomically and without following a link, then has systemd
// read it. It comes after the key: the unit fails to start when it names a key that is missing.
func storeMachineKeyDropIn(ctx context.Context, path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	root, err := nofollow.Open(filepath.Dir(dir), "")
	if err != nil {
		return err
	}
	defer root.Close()
	sub, err := root.MkdirSub(filepath.Base(dir), 0o755)
	if err != nil {
		return err
	}
	defer sub.Close()
	tmp, err := sub.CreateTemp(".vault-machine-key-*.tmp", 0o644)
	if err != nil {
		return err
	}
	name := filepath.Base(tmp.Name())
	_, werr := tmp.WriteString(hostvault.DropInContent)
	if err := errors.Join(werr, tmp.Chmod(0o644), tmp.Sync(), tmp.Close()); err != nil {
		_ = sub.Remove(name)
		return err
	}
	if err := sub.Rename(name, filepath.Base(path)); err != nil {
		_ = sub.Remove(name)
		return err
	}
	if err := sub.Sync(); err != nil {
		return err
	}
	return folders.systemctl(ctx, "daemon-reload")
}

// removeMachineKeyDropIn deletes the drop-in, a missing one as good, and has systemd read the change. It goes
// before the key: without the key the unit must not name it.
func removeMachineKeyDropIn(ctx context.Context, path string) error {
	dir := filepath.Dir(path)
	root, err := nofollow.Open(filepath.Dir(dir), "")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	sub, err := root.Sub(filepath.Base(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer sub.Close()
	if err := sub.Remove(filepath.Base(path)); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := sub.Sync(); err != nil {
		return err
	}
	return folders.systemctl(ctx, "daemon-reload")
}
