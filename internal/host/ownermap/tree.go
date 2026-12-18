package ownermap

import (
	"archive/tar"
	"context"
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

// paxXattr starts the PAX record of an extended attribute in the stream from Write to Place.
const paxXattr = "SCHILY.xattr."

// Tree is a folder in a private folder of root, which nobody else changes while it is read, and the name its entries
// have for a person, the path they come from.
type Tree struct{ Dir, Name string }

// maxProblems is how many numbers a refusal names.
const maxProblems = 20

// CheckTrees reads the owners and ACLs of everything in the trees and returns nil when all of them can move. The error
// names each number that cannot, with the first entry that has it. Nothing is changed.
func (s Shift) CheckTrees(ctx context.Context, trees []Tree) error {
	var problems []string
	seen := map[idError]bool{}
	for _, t := range trees {
		err := walk(ctx, t.Dir, func(e entry) error {
			_, err := s.header(e)
			for _, one := range split(err) {
				var id *idError
				if errors.As(one, &id) {
					if seen[*id] {
						continue
					}
					seen[*id] = true
				}
				problems = append(problems, fmt.Sprintf("%v (for example %s)", one, printable(filepath.Join(t.Name, e.rel))))
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if len(problems) == 0 {
		return nil
	}
	more := ""
	if n := len(problems) - maxProblems; n > 0 {
		problems, more = problems[:maxProblems], fmt.Sprintf("; and %d more", n)
	}
	return errors.New(strings.Join(problems, "; ") + more)
}

// split returns the errors joined in err.
func split(err error) []error {
	var joined interface{ Unwrap() []error }
	switch {
	case err == nil:
		return nil
	case errors.As(err, &joined):
		var out []error
		for _, e := range joined.Unwrap() {
			out = append(out, split(e)...)
		}
		return out
	}
	return []error{err}
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
}

// Write writes the folder dir as a tar stream for Place, with the IDs its entries have in the containers. Sockets and
// pipes are left out, since their program makes them anew.
func (s Shift) Write(ctx context.Context, w io.Writer, dir string) error {
	tw := tar.NewWriter(w)
	links := map[[2]uint64]string{}
	err := walk(ctx, dir, func(e entry) error {
		h, err := s.header(e)
		if err != nil {
			return fmt.Errorf("%s: %w", printable(e.rel), err)
		}
		if h == nil {
			return nil
		}
		if h.Typeflag == tar.TypeReg && e.stat.Nlink > 1 {
			id := [2]uint64{uint64(e.stat.Dev), e.stat.Ino}
			if first, ok := links[id]; ok {
				h.Typeflag, h.Linkname, h.Size, h.PAXRecords = tar.TypeLink, first, 0, nil
			} else {
				links[id] = h.Name
			}
		}
		if err := tw.WriteHeader(h); err != nil || h.Typeflag != tar.TypeReg {
			return err
		}
		return copyFile(ctx, tw, e.path, h.Size)
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

func copyFile(ctx context.Context, w io.Writer, name string, size int64) error {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.CopyN(w, f, size); err != nil {
		return fmt.Errorf("read %s: %w", printable(name), err)
	}
	return ctx.Err()
}

// entry is one entry of a tree with the numbers of the old host.
type entry struct {
	path, rel string
	info      fs.FileInfo
	stat      *syscall.Stat_t
	// xattrs are the ACLs and the attributes of the namespace user.
	xattrs map[string][]byte
}

func walk(ctx context.Context, dir string, visit func(entry) error) error {
	return filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		if rel == "." && !info.IsDir() {
			return fmt.Errorf("%s is no folder", printable(name))
		}
		e := entry{path: name, rel: rel, info: info}
		var ok bool
		if e.stat, ok = info.Sys().(*syscall.Stat_t); !ok {
			return errors.New("the owner of a file cannot be read here")
		}
		if info.IsDir() || info.Mode().IsRegular() {
			if e.xattrs, err = readXattrs(name); err != nil {
				return fmt.Errorf("read the attributes of %s: %w", printable(name), err)
			}
		}
		return visit(e)
	})
}

// header is the entry as Place gets it, nil for one that is left out. The error joins everything that keeps it from
// moving. The setuid bit, the setgid bit of a file and file capabilities give rights to whoever runs a file and never
// move; on a folder the setgid bit only passes its group on.
func (s Shift) header(e entry) (*tar.Header, error) {
	mode := e.info.Mode()
	h := &tar.Header{Name: e.rel, Mode: int64(mode.Perm()), ModTime: e.info.ModTime(), Format: tar.FormatPAX}
	if mode&fs.ModeSticky != 0 {
		h.Mode |= unix.S_ISVTX
	}
	switch {
	case mode.IsDir():
		h.Typeflag = tar.TypeDir
		if mode&fs.ModeSetgid != 0 {
			h.Mode |= unix.S_ISGID
		}
	case mode.IsRegular():
		h.Typeflag, h.Size = tar.TypeReg, e.info.Size()
	case mode&fs.ModeSymlink != 0:
		target, err := os.Readlink(e.path)
		if err != nil {
			return nil, err
		}
		h.Typeflag, h.Linkname = tar.TypeSymlink, target
	case mode&(fs.ModeSocket|fs.ModeNamedPipe) != 0:
		return nil, nil
	default:
		return nil, errors.New("a device is never restored into a rootless engine")
	}
	uid, uerr := s.inside(kindUser, e.stat.Uid)
	gid, gerr := s.inside(kindGroup, e.stat.Gid)
	errs := []error{uerr, gerr}
	h.Uid, h.Gid = int(uid), int(gid)
	for name, v := range e.xattrs {
		if name == xattrACLAccess || name == xattrACLDefault {
			var err error
			if v, err = s.acl(v); err != nil {
				errs = append(errs, err)
			}
		}
		if h.PAXRecords == nil {
			h.PAXRecords = map[string]string{}
		}
		h.PAXRecords[paxXattr+name] = string(v)
	}
	return h, errors.Join(errs...)
}

// moves reports whether an extended attribute goes along: the ACLs and what programs keep for themselves.
func moves(name string) bool {
	return name == xattrACLAccess || name == xattrACLDefault || strings.HasPrefix(name, "user.")
}

func readXattrs(name string) (map[string][]byte, error) {
	list, err := readGrowing(func(b []byte) (int, error) { return unix.Llistxattr(name, b) })
	if err != nil || len(list) == 0 {
		return nil, err
	}
	out := map[string][]byte{}
	for _, n := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if !moves(n) {
			continue
		}
		if out[n], err = readGrowing(func(b []byte) (int, error) { return unix.Lgetxattr(name, n, b) }); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// readGrowing calls read with a larger buffer until the value fits; a file system without attributes has none.
func readGrowing(read func([]byte) (int, error)) ([]byte, error) {
	for size := 1 << 10; ; size *= 4 {
		b := make([]byte, size)
		n, err := read(b)
		switch {
		case errors.Is(err, unix.ERANGE) && size < 1<<20:
			continue
		case errors.Is(err, unix.ENOTSUP):
			return nil, nil
		case err != nil:
			return nil, err
		}
		return slices.Clip(b[:n]), nil
	}
}
