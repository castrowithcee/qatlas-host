package ownermap

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// Place empties the folder dest and fills it from the tar stream of Write. It runs inside the user namespace of the
// engine (Run), as its root, so it can neither touch nor make anything of an account outside the range. The folder
// belongs to that user and its containers, who can change it at any time: no link on the way to dest is followed, and
// everything below is reached through the open folder, which no path leads out of. A missing dest is created.
func Place(dest string, r io.Reader) error { return place(dest, r, nil) }

// place is Place with the function that gives an entry its owner, which tests replace.
func place(dest string, r io.Reader, chown func(name string, uid, gid int) error) error {
	root, err := emptied(dest, true, nil)
	if err != nil {
		return err
	}
	defer root.Close()
	p := placer{root: root, chown: chown}
	if chown == nil {
		p.chown = root.Lchown
	}
	// What new files would inherit is not what the source had.
	if err := p.withDir(".", func(fd int) error { return setXattrs(fd, nil) }); err != nil {
		return err
	}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return p.finish()
		}
		if err != nil {
			return fmt.Errorf("read the data for %s: %w", dest, err)
		}
		if err := p.entry(h, tr); err != nil {
			return fmt.Errorf("restore %s: %w", printable(filepath.Join(dest, h.Name)), err)
		}
	}
}

// Clear removes the folder dest with everything in it, as Place would reach it; a missing one is no error.
func Clear(dest string) error {
	root, err := emptied(dest, false, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_ = root.Close()
	return inParent(dest, "remove", func(parent int, base string) error { return unix.Unlinkat(parent, base, unix.AT_REMOVEDIR) })
}

// inParent does something to the entry name in its open folder.
func inParent(name, what string, do func(parent int, base string) error) error {
	parent, err := openFolder(filepath.Dir(name), false)
	if err != nil {
		return err
	}
	defer unix.Close(parent)
	if err := do(parent, filepath.Base(name)); err != nil {
		return fmt.Errorf("%s %s: %w", what, printable(name), err)
	}
	return nil
}

// kept are the names Strip leaves: the repository of a source and the folder of its settings.
var kept = []string{".git", ".qatlas"}

// Strip empties the folder but for kept.
func Strip(dest string) error {
	root, err := emptied(dest, false, kept)
	if err != nil {
		return err
	}
	return root.Close()
}

// Withdrawn ends the name Withdraw gives a folder.
const Withdrawn = "-withdrawn"

// Withdraw puts Withdrawn behind the name of the folder and removes one that has that name already.
func Withdraw(dest string) error {
	if err := Clear(dest + Withdrawn); err != nil {
		return err
	}
	return inParent(dest, "rename", func(parent int, base string) error { return unix.Renameat(parent, base, parent, base+Withdrawn) })
}

// Prune removes the folder dest if it is empty; one that is not, or is gone, is no error.
func Prune(dest string) error {
	err := inParent(dest, "remove", func(parent int, base string) error { return unix.Unlinkat(parent, base, unix.AT_REMOVEDIR) })
	if errors.Is(err, unix.ENOTEMPTY) || errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Writable reports an error when Place could not empty and fill dest, without changing anything: a link on the way, a
// folder in it that does not belong to the range, or a missing dest whose nearest folder takes no new entry.
func Writable(dest string) error {
	fd, err := openFolder(dest, false)
	for dir := dest; errors.Is(err, fs.ErrNotExist) && dir != "/"; {
		dir = filepath.Dir(dir)
		if fd, err = openFolder(dir, false); err == nil {
			defer unix.Close(fd)
			return access(fd, dir)
		}
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	return writableBelow(fd, dest)
}

func writableBelow(fd int, name string) error {
	if err := access(fd, name); err != nil {
		return err
	}
	names, err := readNames(fd, name)
	if err != nil {
		return err
	}
	for _, n := range names {
		sub, err := unix.Openat(fd, n, pathFlags, 0)
		if errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOENT) {
			continue
		}
		if err != nil {
			return fmt.Errorf("open %s: %w", printable(filepath.Join(name, n)), err)
		}
		err = writableBelow(sub, filepath.Join(name, n))
		_ = unix.Close(sub)
		if err != nil {
			return err
		}
	}
	return nil
}

func access(fd int, name string) error {
	if err := unix.Faccessat(fd, ".", unix.W_OK|unix.X_OK, unix.AT_EACCESS); err != nil {
		return fmt.Errorf("the user of the engine cannot change the folder %s: %w", printable(name), err)
	}
	return nil
}

// pathFlags open a folder only to reach what is in it, which needs no right to read it.
const pathFlags = unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// openFolder opens the folder at the absolute path name with no link on any level, and makes missing levels with
// create.
func openFolder(name string, create bool) (int, error) {
	if !filepath.IsAbs(name) || filepath.Clean(name) != name {
		return -1, fmt.Errorf("%s is no absolute, clean path", printable(name))
	}
	cur, err := unix.Open("/", pathFlags, 0)
	if err != nil {
		return -1, err
	}
	for _, el := range strings.Split(strings.Trim(name, "/"), "/") {
		if el == "" {
			break
		}
		next, err := unix.Openat(cur, el, pathFlags, 0)
		if create && errors.Is(err, unix.ENOENT) {
			if err = unix.Mkdirat(cur, el, 0o755); err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(cur, el, pathFlags, 0)
			}
		}
		_ = unix.Close(cur)
		if errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
			return -1, fmt.Errorf("%s is or leads through a link or something else that is no folder", printable(name))
		}
		if err != nil {
			return -1, fmt.Errorf("open %s: %w", printable(name), err)
		}
		cur = next
	}
	return cur, nil
}

func readNames(fd int, name string) ([]string, error) {
	dir, err := unix.Openat(fd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", printable(name), err)
	}
	f := os.NewFile(uintptr(dir), name)
	defer f.Close()
	return f.Readdirnames(-1)
}

// emptied opens dest and deletes everything in it but the names in keep.
func emptied(dest string, create bool, keep []string) (*os.Root, error) {
	fd, err := openFolder(dest, create)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	root, err := os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", fd))
	if err != nil {
		return nil, err
	}
	names, err := readNames(fd, dest)
	for _, n := range names {
		if err == nil && !slices.Contains(keep, n) {
			err = root.RemoveAll(n)
		}
	}
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("empty %s: %w", dest, err)
	}
	return root, nil
}

type placer struct {
	root  *os.Root
	dirs  []*tar.Header
	chown func(name string, uid, gid int) error
}

func (p *placer) entry(h *tar.Header, r io.Reader) error {
	switch h.Typeflag {
	case tar.TypeDir:
		p.dirs = append(p.dirs, h)
		if filepath.Clean(h.Name) == "." {
			return nil
		}
		return p.root.Mkdir(h.Name, 0o700)
	case tar.TypeSymlink:
		if err := p.root.Symlink(h.Linkname, h.Name); err != nil {
			return err
		}
		return p.chown(h.Name, h.Uid, h.Gid)
	case tar.TypeLink:
		return p.root.Link(h.Linkname, h.Name)
	case tar.TypeReg:
		return p.file(h, r)
	}
	return fmt.Errorf("an entry of the type %q is never restored into a rootless engine", string(h.Typeflag))
}

func (p *placer) file(h *tar.Header, r io.Reader) error {
	f, err := p.root.OpenFile(h.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if err == nil {
		err = p.chown(h.Name, h.Uid, h.Gid)
	}
	if err == nil {
		err = f.Chmod(modeOf(h))
	}
	if err == nil {
		err = setXattrs(int(f.Fd()), h.PAXRecords)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return p.root.Chtimes(h.Name, h.ModTime, h.ModTime)
}

// finish gives the folders their owner, mode, ACLs and time once their content is in, the innermost first.
func (p *placer) finish() error {
	for i := len(p.dirs) - 1; i >= 0; i-- {
		h := p.dirs[i]
		err := p.chown(h.Name, h.Uid, h.Gid)
		if err == nil {
			err = p.root.Chmod(h.Name, modeOf(h))
		}
		if err == nil {
			err = p.withDir(h.Name, func(fd int) error { return setXattrs(fd, h.PAXRecords) })
		}
		if err == nil {
			err = p.root.Chtimes(h.Name, h.ModTime, h.ModTime)
		}
		if err != nil {
			return fmt.Errorf("give the folder %s its owner and mode: %w", printable(h.Name), err)
		}
	}
	return nil
}

func (p *placer) withDir(name string, do func(fd int) error) error {
	d, err := p.root.Open(name)
	if err != nil {
		return err
	}
	defer d.Close()
	return do(int(d.Fd()))
}

// modeOf is the mode of the entry without the setuid bit and, but for a folder, without the setgid bit.
func modeOf(h *tar.Header) fs.FileMode {
	mode := fs.FileMode(h.Mode).Perm()
	if h.Mode&unix.S_ISVTX != 0 {
		mode |= fs.ModeSticky
	}
	if h.Typeflag == tar.TypeDir && h.Mode&unix.S_ISGID != 0 {
		mode |= fs.ModeSetgid
	}
	return mode
}

// setXattrs gives the open entry the attributes of the records and takes inherited ACLs the source did not have. The IDs
// of an ACL are those inside the namespace this process runs in; the kernel turns them into those of the host.
func setXattrs(fd int, records map[string]string) error {
	for _, name := range []string{xattrACLAccess, xattrACLDefault} {
		if _, ok := records[paxXattr+name]; ok {
			continue
		}
		if err := unix.Fremovexattr(fd, name); err != nil && !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) {
			// A file has no default ACL to remove.
			if name != xattrACLDefault || !errors.Is(err, unix.EACCES) {
				return fmt.Errorf("remove an inherited ACL: %w", err)
			}
		}
	}
	for key, v := range records {
		name, ok := strings.CutPrefix(key, paxXattr)
		if !ok || !moves(name) {
			continue
		}
		err := unix.Fsetxattr(fd, name, []byte(v), 0)
		if errors.Is(err, unix.ENOTSUP) && strings.HasPrefix(name, "user.") {
			continue
		}
		if err != nil {
			return fmt.Errorf("set the attribute %s: %w", printable(name), err)
		}
	}
	return nil
}
