// Package sudolink keeps the link that lets sudo find the program on the RHEL family, whose secure_path in
// /etc/sudoers lacks /usr/local/bin. The program itself stays where the installer puts it.
package sudolink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

const (
	// Path is the link, in a directory that secure_path names.
	Path = "/usr/bin/qhost"
	// Target is the program it leads to.
	Target = "/usr/local/bin/qhost"
)

// State is what lies at Path.
type State int

// The states. Foreign is anything but the link to Target; qhost never changes or removes it.
const (
	Missing State = iota
	Present
	Foreign
)

// Wanted reports whether the host below root is of the RHEL family.
func Wanted(root string) bool {
	data, _ := os.ReadFile(filepath.Join("/", root, "etc/os-release"))
	return hostadmin.RHELFamily(string(data))
}

// Check returns what lies at Path below root.
func Check(root string) (State, error) {
	p := filepath.Join("/", root, Path)
	info, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Missing, nil
	case err != nil:
		return Foreign, err
	case info.Mode()&fs.ModeSymlink == 0:
		return Foreign, nil
	}
	target, err := os.Readlink(p)
	if err != nil {
		return Foreign, err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(Path), target)
	}
	if filepath.Clean(target) != Target {
		return Foreign, nil
	}
	return Present, nil
}

// Ensure makes the link if nothing lies at Path and returns the state after it.
func Ensure(root string) (State, error) {
	state, err := Check(root)
	if err != nil || state != Missing {
		return state, err
	}
	if err := os.Symlink(Target, filepath.Join("/", root, Path)); err != nil {
		return Missing, err
	}
	return Present, nil
}

// Remove deletes the link to Target; anything else at Path stays.
func Remove(root string) error {
	state, err := Check(root)
	if err != nil || state != Present {
		return err
	}
	return os.Remove(filepath.Join("/", root, Path))
}
