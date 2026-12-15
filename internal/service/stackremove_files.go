package service

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// stackFolderShape tells whether folder can be the folder of a stack: the root of the source or one plain name that
// is not hidden.
func stackFolderShape(folder string) bool {
	return folder == stacks.RootFolder || checkFolderName(folder) == nil
}

// rootKept are the names at the root of a source that never belong to a stack.
var rootKept = []string{".git", stacks.SettingsTop}

// folderEntries lists the names directly in the folder of a stack, sorted, without rootKept for a stack at the root.
// A folder that is gone has none. exists is false for it.
func folderEntries(source, folder string) (names []string, exists bool, err error) {
	rel := folder
	if folder == stacks.RootFolder {
		rel = ""
	}
	d, err := nofollow.Open(source, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer d.Close()
	if names, err = d.Names(); err != nil {
		return nil, true, err
	}
	if folder == stacks.RootFolder {
		names = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(rootKept, n) })
	}
	slices.Sort(names)
	return names, true, nil
}

// deleteEntries deletes the folder of a stack, or the given names for a stack at the root. No link is followed and
// nothing outside of the folder is touched; the caller has checked that nothing is mounted in it.
func deleteEntries(source, folder string, names []string) error {
	if !stackFolderShape(folder) {
		return errors.New("the folder is not the folder of a stack")
	}
	d, err := nofollow.Open(source, "")
	if err != nil {
		return err
	}
	defer d.Close()
	if folder != stacks.RootFolder {
		names = []string{folder}
	}
	for _, n := range names {
		if slices.Contains(rootKept, n) {
			return errors.New(n + " is never deleted")
		}
		if err := d.RemoveAll(n); err != nil {
			return err
		}
	}
	return d.Sync()
}

// hasSettingsFile tells whether the source has the settings file of the stack on disk.
func hasSettingsFile(source, stack string) (bool, error) {
	_, err := os.Lstat(filepath.Join(source, stacks.SettingsPath(stack)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// deleteSettingsFile deletes the settings file of the stack; a missing one is no error.
func deleteSettingsFile(source, stack string) error {
	d, err := nofollow.Open(source, stacks.SettingsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Remove(filepath.Base(stacks.SettingsPath(stack))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return d.Sync()
}

// mountPoints lists the mount points this process sees.
func mountPoints() ([]string, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseMountInfo(f)
}

func parseMountInfo(r io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 5 {
			return nil, errors.New("the list of mounts cannot be read")
		}
		out = append(out, unescapeMount(f[4]))
	}
	return out, sc.Err()
}

// unescapeMount turns the octal escapes of the kernel, such as \040 for a space, back.
func unescapeMount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// mountedIn returns the mounts that deleting the folder dir would reach into: those below it, and dir itself unless
// it is the root of a source, which stays and which the sandbox of the service mounts itself.
func mountedIn(mounts []string, dir string, root bool) ([]string, error) {
	real, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range mounts {
		if (m == real && !root) || strings.HasPrefix(m, real+"/") {
			out = append(out, m)
		}
	}
	return out, nil
}
