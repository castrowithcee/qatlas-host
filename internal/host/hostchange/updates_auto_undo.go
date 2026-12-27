package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// prepareUndo refuses, before the first step of an undo, every file and folder the steps would refuse, so that a
// refusal changes nothing. The timer drop-in may have been written again since the setup by a change of the
// schedule (Reschedule); while it still holds exactly a drop-in of qhost, its state after the change is taken
// from now. Any other file must still be the one the setup left.
func (h AutoHost) prepareUndo(st *autoState) error {
	timer, _, _ := h.TimerDropIn("x")
	gone := map[string]bool{} // the files the undo removes or that are gone already
	for i := range st.Files {
		f := &st.Files[i]
		if err := h.undoableFile(f, timer.Path); err != nil {
			return err
		}
		if !f.Existed {
			gone[f.Path], gone[unfinishedPath(f.Path)] = true, true
		}
	}
	for _, d := range st.NewDirs {
		if err := onlyThese(d, gone); err != nil {
			return err
		}
	}
	return nil
}

// cutOff completes the state of a setup that did not finish. Its package may not be there yet or not any more; a timer that
// came with it is then unknown to systemd.
func (h AutoHost) cutOff(ctx context.Context, st *autoState) error {
	for i := range st.Files {
		if err := st.Files[i].settleOnly(nil); err != nil {
			return err
		}
	}
	be, err := h.backend()
	if err != nil {
		return err
	}
	now, err := be.AutoUpdates(ctx, h.Env)
	if err != nil {
		return err
	}
	if st.Installed && !now.Installed {
		st.Installed = false
		there := append(now.Timers, now.Variants...)
		st.Timers = slices.DeleteFunc(st.Timers, func(t pkgmgr.TimerState) bool {
			return !slices.ContainsFunc(there, func(n pkgmgr.TimerState) bool { return n.Unit == t.Unit && n.Enabled != "" })
		})
	}
	return nil
}

// undoableFile refuses a file the restore step would refuse, and takes the state after the change of a timer
// drop-in that is still one of qhost from now.
func (h AutoHost) undoableFile(f *fileState, timer string) error {
	if f.After == nil {
		if !f.Existed {
			return Refusef("the state of %s after the setup is unknown; nothing was undone", f.Path)
		}
		return nil
	}
	if !f.Existed && !f.After.Exists {
		return nil
	}
	now, err := captureFile(f.Path)
	if err != nil {
		return err
	}
	cur := fileResult{Exists: now.Existed, Meta: now.Meta}
	if cur.Exists {
		cur.SHA256 = sha256Hex(now.Content)
	}
	switch {
	case !cur.Exists && f.Existed:
		return Refusef("%s no longer exists; nothing was undone", f.Path)
	case !cur.Exists, sameResult(cur, *f.After):
	case f.Path == timer && h.ownTimerDropIn(now.Content):
		f.After = &cur
	default:
		return Refusef("%s changed after the setup; nothing was undone", f.Path)
	}
	return nil
}

// sameResult reports whether a file is still the same entry with the same content.
func sameResult(a, b fileResult) bool {
	return a.Exists && b.Exists && a.Meta != nil && b.Meta != nil && a.Meta.Dev == b.Meta.Dev && a.Meta.Ino == b.Meta.Ino &&
		a.SHA256 == b.SHA256
}

// ownTimerDropIn reports whether content is exactly the timer drop-in qhost writes, for the time it names.
func (h AutoHost) ownTimerDropIn(content []byte) bool {
	for _, line := range strings.Split(string(content), "\n") {
		if cal, ok := strings.CutPrefix(line, "OnCalendar="); ok && cal != "" {
			f, _, ok := h.TimerDropIn(cal)
			return ok && f.Content == string(content)
		}
	}
	return false
}

// onlyThese refuses a folder the setup created that now holds an entry the undo does not remove, since the undo
// removes the folder only while it is empty. A folder that is gone is fine.
func onlyThese(dir string, gone map[string]bool) error {
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.IsDir():
		return Refusef("%s is no longer a folder; nothing was undone", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !gone[filepath.Join(dir, e.Name())] {
			return Refusef("%s holds %s, which the setup did not write; nothing was undone", dir, e.Name())
		}
	}
	return nil
}

// rewriteFile replaces the regular file path with content through a new file in the same folder, which keeps the
// owner and mode, so that a reader never sees half a file. No link is followed.
func rewriteFile(path, content string) error {
	dir, name, err := openParentDir(path)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	var st unix.Stat_t
	if err := unix.Fstatat(dir, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return fmt.Errorf("%s is not a regular file; it is left as it is", path)
	}
	return replaceAt(dir, name, []byte(content), int(st.Uid), int(st.Gid), st.Mode&0o7777)
}
