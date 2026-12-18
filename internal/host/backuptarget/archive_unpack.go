package backuptarget

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Unpack describes the unpacking of an archive into a private folder. An archive is input that is not trusted, so
// nothing is written outside Dest: names are made relative, never lead out with "..", and nothing is ever written
// through a link, because a link of the archive that lies in the path of a later entry is refused.
type Unpack struct {
	// Dest is the existing folder, a real folder and not a link, that the archive is unpacked into.
	Dest string
	// Selected are the absolute paths to take; none takes the whole archive.
	Selected []string
	// Optional are paths taken in addition to Selected when the archive holds them, and no error when it does not.
	Optional []string
	Limits
	// Chown gives an entry the owner and group of the archive; nil uses os.Lchown. A zip archive has none.
	Chown func(name string, uid, gid int) error
	// ACLs keeps the ACLs of a tar archive, with the numbers of the old host; they are dropped otherwise.
	ACLs bool
}

// Unpacker unpacks the entries that Place gets one by one, as UnpackArchive does for a whole file. The entries come from
// WalkTar, which checks them, so that a stream can be unpacked while it is read.
type Unpacker struct {
	Unpack
	dirs []Entry
}

// NewUnpacker prepares unpacking into u.Dest; Selected and the limits are those of whoever walks the archive.
func NewUnpacker(u Unpack) (*Unpacker, error) {
	if info, err := os.Lstat(u.Dest); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder to unpack into", u.Dest)
	}
	if u.Chown == nil {
		u.Chown = os.Lchown
	}
	return &Unpacker{Unpack: u}, nil
}

// UnpackArchive checks the whole archive against the limits and unpacks the selected entries below Dest. Files, folders
// and symbolic links come back with their mode (without setuid and setgid), owner and time; a symbolic link is
// written as it is and never followed; a hard link joins a file of the archive that was unpacked before it. A device,
// a pipe, a second file of the same name, a name that leads out and a link in the path of an entry end the run. Every
// path asked for must have been found.
func UnpackArchive(name string, u Unpack) error {
	k, err := NewUnpacker(u)
	if err != nil {
		return err
	}
	var sel []string
	for _, s := range u.Selected {
		sel = append(sel, SelectedPath(s))
	}
	required := len(sel)
	for _, s := range u.Optional {
		sel = append(sel, SelectedPath(s))
	}
	hit := make([]bool, len(sel))
	_, err = walkArchive(name, u.Limits, func(e Entry, r io.Reader) error {
		taken := len(sel) == 0
		for i, s := range sel {
			if s == "" || selects([]string{s}, e.Path) {
				hit[i], taken = true, true
			}
		}
		if !taken {
			return nil
		}
		return k.Place(e, r)
	})
	if err != nil {
		return err
	}
	for i, ok := range hit[:required] {
		if !ok {
			return fmt.Errorf("the archive holds nothing at %s", u.Selected[i])
		}
	}
	return k.Finish()
}

// ReadArchiveFiles reads the small files at the absolute paths from the archive in one pass, none larger than limit. A
// path the archive does not hold as a file is missing in the answer.
func ReadArchiveFiles(name string, lim Limits, limit int64, paths ...string) (map[string][]byte, error) {
	out := map[string][]byte{}
	_, err := walkArchive(name, lim, func(e Entry, r io.Reader) error {
		if e.Kind != EntryFile || !slices.Contains(paths, "/"+e.Path) {
			return nil
		}
		if e.Size > limit {
			return fmt.Errorf("%s in the archive is larger than %d bytes", e.Path, limit)
		}
		data, err := io.ReadAll(io.LimitReader(r, limit))
		out["/"+e.Path] = data
		return err
	})
	return out, err
}

// Place writes one entry below Dest.
func (k *Unpacker) Place(e Entry, r io.Reader) error {
	if err := k.makeParents(e.Path); err != nil {
		return err
	}
	dest := filepath.Join(k.Dest, e.Path)
	switch e.Kind {
	case EntryDir:
		if err := os.Mkdir(dest, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if info, err := os.Lstat(dest); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is a folder in the archive and something else before it", e.Path)
		}
		k.dirs = append(k.dirs, e)
		return nil
	case EntrySymlink:
		if err := os.Symlink(e.Target, dest); err != nil {
			return fmt.Errorf("write the link %s: %w", e.Path, err)
		}
		return k.setOwner(dest, e)
	case EntryHardlink:
		return k.link(e, dest)
	}
	return k.writeFile(e, dest, r)
}

// makeParents creates the folders above rel, with the mode 0755 and owned by root, and refuses one that is a link or a
// file: that is how an archive would lead a later entry out of the folder.
func (k *Unpacker) makeParents(rel string) error {
	cur := k.Dest
	parts := strings.Split(rel, "/")
	for _, p := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, p)
		info, err := os.Lstat(cur)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := os.Mkdir(cur, 0o755); err != nil {
				return err
			}
		case err != nil:
			return err
		case !info.IsDir():
			return fmt.Errorf("the entry %s lies below a link or a file of the archive, which would lead it out of the folder", rel)
		}
	}
	return nil
}

func (k *Unpacker) writeFile(e Entry, dest string, r io.Reader) error {
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("the archive holds %s twice", e.Path)
		}
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, e.Size+1))
	if err == nil && n != e.Size {
		err = fmt.Errorf("the data of %s does not match its size in the archive", e.Path)
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(dest, e.Mode); err != nil {
		return err
	}
	if err := k.setOwner(dest, e); err != nil {
		return err
	}
	if err := k.setACLs(dest, e); err != nil {
		return err
	}
	return os.Chtimes(dest, e.Time, e.Time)
}

// link joins a hard link to a regular file that was unpacked before it, reached without a link in its path.
func (k *Unpacker) link(e Entry, dest string) error {
	cur := k.Dest
	parts := strings.Split(e.Target, "/")
	for i, p := range parts {
		cur = filepath.Join(cur, p)
		info, err := os.Lstat(cur)
		if err != nil || (i < len(parts)-1 && !info.IsDir()) || (i == len(parts)-1 && !info.Mode().IsRegular()) {
			return fmt.Errorf("the hard link %s points to %s, which is no file of the archive unpacked before it", e.Path, e.Target)
		}
	}
	return os.Link(cur, dest)
}

func (k *Unpacker) setOwner(name string, e Entry) error {
	if e.UID < 0 || e.GID < 0 {
		return nil
	}
	if err := k.Chown(name, e.UID, e.GID); err != nil {
		return fmt.Errorf("give %s its owner: %w", e.Path, err)
	}
	return nil
}

// Finish gives the folders of the archive their mode, owner and time, the innermost first, after their content is
// in, so that a folder without write permission can still be filled.
func (k *Unpacker) Finish() error {
	slices.SortStableFunc(k.dirs, func(a, b Entry) int { return strings.Count(b.Path, "/") - strings.Count(a.Path, "/") })
	for _, e := range k.dirs {
		dest := filepath.Join(k.Dest, e.Path)
		if err := os.Chmod(dest, e.Mode); err != nil {
			return err
		}
		if err := k.setOwner(dest, e); err != nil {
			return err
		}
		if err := k.setACLs(dest, e); err != nil {
			return err
		}
		if err := os.Chtimes(dest, e.Time, e.Time); err != nil {
			return err
		}
	}
	return nil
}

// FreeSpaceLimit is the most data an archive may hold to be unpacked below dir (or its nearest folder that exists and can be read): half
// of the free space, since the copy to its place can need as much again on the same disk.
func FreeSpaceLimit(dir string) (int64, error) {
	for {
		var st unix.Statfs_t
		err := unix.Statfs(dir, &st)
		if err == nil {
			return int64(st.Bavail) * int64(st.Bsize) / 2, nil
		}
		if (!errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission)) || dir == "/" {
			return 0, err
		}
		dir = filepath.Dir(dir)
	}
}
