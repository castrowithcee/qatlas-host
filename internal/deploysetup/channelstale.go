package deploysetup

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// The kit refuses a socket lock that the service does not own, so the socket and lock an earlier release left to
// another user keep the service from starting. The kit names the lock as the socket plus this suffix.
const (
	channelSocketSuffix = ".sock"
	channelLockSuffix   = ".lock"
)

func (h Host) foreign(uid uint32) bool {
	if h.Foreign != nil {
		return h.Foreign(uid)
	}
	return int(uid) != os.Geteuid()
}

// StaleChannelFiles returns the names of the socket and the lock of the deploy channel that belong to another user
// than the service. The channel directory must belong to the user running the setup and no process may hold the
// lock, otherwise it returns none. It follows no link and changes nothing.
func (h Host) StaleChannelFiles() ([]string, error) { return h.staleChannel(false) }

// RemoveStaleChannel deletes what StaleChannelFiles names, the socket first, while it holds the lock.
func (h Host) RemoveStaleChannel() error {
	_, err := h.staleChannel(true)
	return err
}

// channelDirOwned reports whether dirPath is a folder, not a link, of the user running the setup.
func (h Host) channelDirOwned(dirPath string) (bool, error) {
	info, err := h.lstat(dirPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return info.IsDir() && ok && int(st.Uid) == os.Geteuid(), nil
}

// lockFree reports whether the lock file can be taken without a process holding it, and whether it exists. The
// returned file keeps the lock until it is closed. A lock that is a link or no plain file is neither free nor
// absent: the channel stays as it is.
func lockFree(dir *nofollow.Dir, name string) (f *os.File, exists, ok bool) {
	f, err := dir.OpenFile(name, os.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, true
	}
	if err != nil {
		return nil, false, false
	}
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() ||
		syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		_ = f.Close()
		return nil, false, false
	}
	return f, true, true
}

func (h Host) staleChannel(remove bool) ([]string, error) {
	ep := control.DeployEndpoint()
	dirPath := h.path(ep.Dir)
	if owned, err := h.channelDirOwned(dirPath); !owned || err != nil {
		return nil, err
	}
	dir, err := nofollow.Open(dirPath, "")
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	sock := ep.SocketBase + channelSocketSuffix
	lock := sock + channelLockSuffix
	f, haveLock, ok := lockFree(dir, lock)
	if !ok {
		return nil, nil
	}
	if f != nil {
		defer f.Close()
	}
	names := []string{sock}
	if haveLock {
		names = append(names, lock)
	}
	return h.foreignAmong(dir, names, remove)
}

// foreignAmong returns the names that belong to another user and deletes them when remove is set.
func (h Host) foreignAmong(dir *nofollow.Dir, names []string, remove bool) ([]string, error) {
	var found []string
	for _, name := range names {
		li, err := dir.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) || err == nil && (li.Mode&fs.ModeDir != 0 || !h.foreign(li.UID)) {
			continue
		}
		if err != nil {
			return found, err
		}
		found = append(found, name)
		if remove {
			if err := dir.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return found, err
			}
		}
	}
	return found, nil
}

// planStaleChannel adds the step that removes the socket and lock of the channel an earlier release left to
// another user.
func (h Host) planStaleChannel(plan *Plan, ep localipc.ServiceEndpoint) {
	names, err := h.StaleChannelFiles()
	if err != nil || len(names) == 0 {
		return
	}
	command := "rm"
	for _, n := range names {
		command += " " + filepath.Join(ep.Dir, n)
	}
	plan.Steps = append(plan.Steps, Step{Command: command + " (left by an earlier release, no process holds the lock)",
		do: func(context.Context) error { return h.RemoveStaleChannel() }})
}
