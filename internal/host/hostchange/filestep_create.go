package hostchange

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

// createFileAt creates the file name in dir with the owner and group of dir. The file appears under its name in one step,
// whole and with its permissions, so that a process that ends meanwhile leaves no part of it there, and it never replaces
// one that appeared since. It leaves nothing behind when a step fails.
func createFileAt(dir int, name, path string, content []byte, ops fileOps) error {
	var parent unix.Stat_t
	if err := unix.Fstat(dir, &parent); err != nil {
		return err
	}
	fill := func(fd int) error {
		if err := writeInPlace(fd, content); err != nil {
			return err
		}
		if err := ops.chown(fd, int(parent.Uid), int(parent.Gid)); err != nil {
			return err
		}
		return unix.Fchmod(fd, newFileMode(parent.Mode&0o7777))
	}
	return createWhole(dir, name, path, fill)
}

// createWhole lets fill write a new file, root only until fill says otherwise, and then gives it its name.
func createWhole(dir int, name, path string, fill func(fd int) error) error {
	done, err := createNameless(dir, name, fill)
	if err == nil && !done {
		err = createNamed(dir, name, path, fill)
	}
	if errors.Is(err, unix.EEXIST) {
		return fmt.Errorf("%s exists already", path)
	}
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	return unix.Fsync(dir)
}

// createNameless fills a file without a name and then links it to name; the kernel drops such a file with the process.
// done is false where the file system or the kernel cannot do that.
var createNameless = func(dir int, name string, fill func(fd int) error) (done bool, err error) {
	fd, err := unix.Openat(dir, ".", unix.O_TMPFILE|unix.O_RDWR|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return false, nil
	}
	defer unix.Close(fd)
	if err := fill(fd); err != nil {
		return false, err
	}
	err = unix.Linkat(unix.AT_FDCWD, "/proc/self/fd/"+strconv.Itoa(fd), dir, name, unix.AT_SYMLINK_FOLLOW)
	if errors.Is(err, unix.EEXIST) {
		return false, err
	}
	return err == nil, nil
}

// unfinishedName is the name of the file at path while createNamed fills it. It follows from the path, so that the next
// write and the restore find what a process that ended left.
func unfinishedName(path string) string { return ".qhost-new-" + sha256Hex([]byte(path))[:16] }

func createNamed(dir int, name, path string, fill func(fd int) error) error {
	tmp := unfinishedName(path)
	if err := removeUnfinished(dir, path); err != nil {
		return err
	}
	fd, err := unix.Openat(dir, tmp, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", joinPath(filepath.Dir(path), tmp), err)
	}
	defer unix.Close(fd)
	if err = fill(fd); err == nil {
		err = publishNew(dir, tmp, name)
	}
	if err != nil {
		_ = unlinkSame(dir, tmp, fd, 0)
	}
	return err
}

// removeUnfinished removes what createNamed left for path. The name alone does not make it a file of qhost: it must also
// be a plain one of the user qhost runs as or, as just before it gets its name, of the owner of the folder.
func removeUnfinished(dir int, path string) error {
	tmp := unfinishedName(path)
	var st, parent unix.Stat_t
	if err := unix.Fstatat(dir, tmp, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return fmt.Errorf("read %s: %w", joinPath(filepath.Dir(path), tmp), err)
	}
	if err := unix.Fstat(dir, &parent); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || !onlyNames(dir, filepath.Base(path), st) || int(st.Uid) != os.Geteuid() && st.Uid != parent.Uid {
		return nil
	}
	if err := unix.Unlinkat(dir, tmp, 0); err != nil && !errors.Is(err, unix.ENOENT) {
		return fmt.Errorf("remove %s: %w", joinPath(filepath.Dir(path), tmp), err)
	}
	return unix.Fsync(dir)
}

// onlyNames says that the file has no name but its own and, where publishNew stopped halfway, name.
func onlyNames(dir int, name string, st unix.Stat_t) bool {
	var made unix.Stat_t
	return st.Nlink == 1 || st.Nlink == 2 && unix.Fstatat(dir, name, &made, unix.AT_SYMLINK_NOFOLLOW) == nil && made.Dev == st.Dev && made.Ino == st.Ino
}

func unfinishedPath(path string) string {
	return filepath.Join(filepath.Dir(path), unfinishedName(path))
}

func leftUnfinished(path string) bool {
	_, err := os.Lstat(unfinishedPath(path))
	return err == nil
}

// publishNew gives the file tmp in dir its name and never replaces one that is there, which is EEXIST. Not every file
// system knows such a rename; a link that is made and then loses its first name does the same.
func publishNew(dir int, tmp, name string) error {
	err := unix.Renameat2(dir, tmp, dir, name, unix.RENAME_NOREPLACE)
	if err == nil || errors.Is(err, unix.EEXIST) {
		return err
	}
	if err := unix.Linkat(dir, tmp, dir, name, 0); err != nil {
		return err
	}
	return unix.Unlinkat(dir, tmp, 0)
}
