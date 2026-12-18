package backuptarget

import (
	"archive/tar"
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"
	"time"
)

// The archive formats of an export and an import.
const (
	FormatTar = "tar"
	FormatZip = "zip"
)

// The limits of what an archive may name. A name is a path below the folder it is unpacked into.
const (
	maxEntryPath  = 4096
	maxEntryName  = 255
	maxLinkTarget = 4096
	// MaxEntries is the most entries an archive may hold, so that it cannot use up the inodes of the disk.
	MaxEntries = 1 << 20
	// listedEntries is how many entries a Listing keeps; the counts cover all of them.
	listedEntries = 5000
)

// EntryKind is what an entry of an archive is. Devices, pipes and sockets are not entries qhost reads.
type EntryKind string

const (
	EntryFile     EntryKind = "file"
	EntryDir      EntryKind = "dir"
	EntrySymlink  EntryKind = "symlink"
	EntryHardlink EntryKind = "hardlink"
)

// Entry is one entry of an archive with its name made safe: relative, clean, without "..", the way it lies below the
// folder it is unpacked into. UID and GID are -1 where the format has none (zip).
type Entry struct {
	Path string
	Kind EntryKind
	Size int64
	// Mode holds the permission bits and the sticky bit; the setuid and setgid bits are never kept.
	Mode     fs.FileMode
	UID, GID int
	Time     time.Time
	// Target is the target of a link: as written for a symbolic link, a path below the folder for a hard link.
	Target string
	// ACL and DefaultACL are the ACLs of the entry as the kernel keeps them, with the numbers of the old host; nil when
	// the archive has none and badACL when it has one that cannot be read.
	ACL, DefaultACL []byte
}

// Limits bound what an archive may be before anything is written.
type Limits struct {
	// MaxBytes is the most data, all files together, an archive may hold.
	MaxBytes   int64
	MaxEntries int
}

// Listing is what an archive holds, for a person to look at before anything is restored.
type Listing struct {
	Format string
	// Entries are the first entries in the order of the archive; More counts those not listed.
	Entries []Entry
	More    int
	Files   int
	Dirs    int
	Links   int
	Bytes   int64
	// Unmatched are the paths asked for that no entry lies at or below.
	Unmatched []string
}

// archiveSource reads the entries of an archive one by one; Next returns io.EOF after the last. The reader serves the
// data of a file entry.
type archiveSource interface {
	Next() (Entry, io.Reader, error)
}

// openArchive opens the file without following a link, requires a regular file and picks the format by its first
// bytes.
func openArchive(name string) (archiveSource, string, func() error, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", nil, fmt.Errorf("open the archive: %w", err)
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, "", nil, fmt.Errorf("%s is not a regular file", name)
	}
	magic := make([]byte, 4)
	n, _ := io.ReadFull(f, magic)
	magic = magic[:n]
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, "", nil, err
	}
	switch {
	case len(magic) >= 2 && magic[0] == 0x1f && magic[1] == 0x8b:
		_ = f.Close()
		return nil, "", nil, errors.New("the archive is compressed; only a plain tar or zip archive is read")
	case len(magic) == 4 && string(magic[:2]) == "PK" && (magic[2] == 3 || magic[2] == 5):
		zr, err := zip.NewReader(f, info.Size())
		if err != nil {
			_ = f.Close()
			return nil, "", nil, fmt.Errorf("read the zip archive: %w", err)
		}
		return &zipSource{files: zr.File}, FormatZip, f.Close, nil
	}
	return &tarSource{r: tar.NewReader(f)}, FormatTar, f.Close, nil
}

type tarSource struct{ r *tar.Reader }

func (s *tarSource) Next() (Entry, io.Reader, error) {
	for {
		h, err := s.r.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return Entry{}, nil, io.EOF
			}
			return Entry{}, nil, fmt.Errorf("read the tar archive: %w", err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		e := Entry{Size: h.Size, Mode: safeMode(fs.FileMode(h.Mode&0o777)) | stickyOf(h.Mode), UID: h.Uid, GID: h.Gid, Time: h.ModTime}
		switch h.Typeflag {
		case tar.TypeReg, tar.TypeRegA:
			e.Kind = EntryFile
		case tar.TypeDir:
			e.Kind, e.Size = EntryDir, 0
		case tar.TypeSymlink:
			e.Kind, e.Size, e.Target = EntrySymlink, 0, h.Linkname
		case tar.TypeLink:
			e.Kind, e.Size, e.Target = EntryHardlink, 0, h.Linkname
		default:
			return Entry{}, nil, fmt.Errorf("%q is a special entry (type %q: a device, pipe or sparse file), which qhost does not restore", h.Name, string(h.Typeflag))
		}
		e.Path = h.Name
		e.ACL, e.DefaultACL = archiveACLs(h)
		return e, s.r, nil
	}
}

// safeMode keeps the permission bits only: the setuid and setgid bits of an archive never pass.
func safeMode(m fs.FileMode) fs.FileMode { return m & fs.ModePerm }

func stickyOf(mode int64) fs.FileMode {
	if mode&0o1000 != 0 {
		return fs.ModeSticky
	}
	return 0
}

type zipSource struct {
	files []*zip.File
	next  int
}

func (s *zipSource) Next() (Entry, io.Reader, error) {
	if s.next >= len(s.files) {
		return Entry{}, nil, io.EOF
	}
	f := s.files[s.next]
	s.next++
	m := f.Mode()
	e := Entry{Path: f.Name, Mode: safeMode(m) | (m & fs.ModeSticky), UID: -1, GID: -1, Time: f.Modified}
	switch {
	case m.IsDir() || strings.HasSuffix(f.Name, "/"):
		e.Kind = EntryDir
		return e, nil, nil
	case m.IsRegular():
		e.Kind, e.Size = EntryFile, int64(f.UncompressedSize64)
	case m&fs.ModeType == fs.ModeSymlink:
		e.Kind = EntrySymlink
	default:
		return Entry{}, nil, fmt.Errorf("%q is a special entry (a device, pipe or socket), which qhost does not restore", f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return Entry{}, nil, fmt.Errorf("read %q: %w", f.Name, err)
	}
	if e.Kind == EntrySymlink {
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, maxLinkTarget+1))
		if err != nil || len(b) > maxLinkTarget {
			return Entry{}, nil, fmt.Errorf("the link %q has no usable target", f.Name)
		}
		e.Target = string(b)
		return e, nil, nil
	}
	return e, &closeAtEOF{rc}, nil
}

// closeAtEOF closes a zip entry once its data is read to the end.
type closeAtEOF struct{ rc io.ReadCloser }

func (c *closeAtEOF) Read(p []byte) (int, error) {
	n, err := c.rc.Read(p)
	if err != nil {
		_ = c.rc.Close()
	}
	return n, err
}

// cleanEntryName makes the name of an entry a clean relative path below the folder it is unpacked into: a leading
// slash and "." parts are dropped, a ".." part, a control character, a too long name and a too long part are refused.
// The empty result is the root of the archive.
func cleanEntryName(name string) (string, error) {
	if len(name) > maxEntryPath {
		return "", fmt.Errorf("the name of an entry is longer than %d bytes", maxEntryPath)
	}
	var keep []string
	for _, p := range strings.Split(name, "/") {
		switch {
		case p == "" || p == ".":
			continue
		case p == "..":
			return "", fmt.Errorf("the entry %q leads out of the folder with ..", name)
		case len(p) > maxEntryName:
			return "", fmt.Errorf("a part of the name of an entry is longer than %d bytes", maxEntryName)
		case hasControl(p):
			return "", fmt.Errorf("the entry %q has a control character in its name", name)
		}
		keep = append(keep, p)
	}
	return path.Join(keep...), nil
}

// checkEntry makes the name of the entry safe and checks what the entry points to.
func checkEntry(e Entry) (Entry, error) {
	p, err := cleanEntryName(e.Path)
	if err != nil {
		return e, err
	}
	e.Path = p
	switch e.Kind {
	case EntrySymlink:
		if e.Target == "" || len(e.Target) > maxLinkTarget || hasControl(e.Target) {
			return e, fmt.Errorf("the link %q has no usable target", e.Path)
		}
	case EntryHardlink:
		if e.Target, err = cleanEntryName(e.Target); err != nil || e.Target == "" {
			return e, fmt.Errorf("the hard link %q has no usable target", e.Path)
		}
	}
	if e.Path == "" && e.Kind != EntryDir {
		return e, errors.New("an entry has no name")
	}
	return e, nil
}

// walkArchive reads every entry of the archive in order, with its name made safe, and stops at the first entry that is
// refused or beyond the limits. The entry of the root folder is skipped. visit gets the data of a file entry, which it
// must read completely or leave; it is never read more than Size bytes.
func walkArchive(name string, lim Limits, visit func(Entry, io.Reader) error) (string, error) {
	src, format, closeFn, err := openArchive(name)
	if err != nil {
		return "", err
	}
	defer closeFn()
	return format, walkEntries(src, lim, visit)
}

// WalkTar checks every entry of the tar stream r the way the unpacking of an archive does, and hands it to visit as
// walkArchive does. It stops at the end of the tar, which the stream may go on behind.
func WalkTar(r io.Reader, lim Limits, visit func(Entry, io.Reader) error) error {
	return walkEntries(&tarSource{r: tar.NewReader(r)}, lim, visit)
}

func walkEntries(src archiveSource, lim Limits, visit func(Entry, io.Reader) error) error {
	var count int
	var total int64
	links := map[string]bool{}
	for {
		e, r, err := src.Next()
		if errors.Is(err, io.EOF) {
			if count == 0 {
				return errors.New("the archive is empty or not a tar or zip archive")
			}
			return nil
		}
		if err != nil {
			return err
		}
		if e, err = checkEntry(e); err != nil {
			return err
		}
		count++
		total += e.Size
		switch {
		case lim.MaxEntries > 0 && count > lim.MaxEntries:
			return fmt.Errorf("the archive holds more than %d entries", lim.MaxEntries)
		case e.Size < 0 || (lim.MaxBytes > 0 && total > lim.MaxBytes):
			return fmt.Errorf("the archive holds more data than the %d bytes that fit on the disk", lim.MaxBytes)
		}
		if e.Path == "" {
			continue
		}
		if err := checkBelowLink(links, e); err != nil {
			return err
		}
		if err := visit(e, r); err != nil {
			return err
		}
	}
}

// checkBelowLink refuses an entry that lies below a link entry of the archive, which would lead it out of the folder it
// is unpacked into, and remembers a link entry. A hard link is not remembered, since it names a file.
func checkBelowLink(links map[string]bool, e Entry) error {
	for i := 0; i < len(e.Path); i++ {
		if e.Path[i] == '/' && links[e.Path[:i]] {
			return fmt.Errorf("the entry %s lies below the link %s of the archive, which would lead it out of the folder", e.Path, e.Path[:i])
		}
	}
	if e.Kind == EntrySymlink {
		links[e.Path] = true
	}
	return nil
}

// selects tells whether the entry lies at or below one of the selected paths; no selection takes every entry.
func selects(sel []string, p string) bool {
	if len(sel) == 0 {
		return true
	}
	for _, s := range sel {
		if p == s || strings.HasPrefix(p, s+"/") {
			return true
		}
	}
	return false
}

// SelectedPath turns a path of the snapshot as a person names it (absolute, "/" for all) into the form of an entry.
func SelectedPath(p string) string { return strings.Trim(path.Clean("/"+p), "/") }

// InspectArchive reads the whole archive, checks every entry the way the unpacking does and returns what it holds.
// selected are the paths a restore would take, absolute; those no entry lies at or below come back in Unmatched.
func InspectArchive(name string, lim Limits, selected ...string) (Listing, error) {
	sel := make([]string, len(selected))
	for i, s := range selected {
		sel[i] = SelectedPath(s)
	}
	hit := make([]bool, len(sel))
	var l Listing
	format, err := walkArchive(name, lim, func(e Entry, _ io.Reader) error {
		for i, s := range sel {
			if s == "" || selects([]string{s}, e.Path) {
				hit[i] = true
			}
		}
		switch e.Kind {
		case EntryFile:
			l.Files++
			l.Bytes += e.Size
		case EntryDir:
			l.Dirs++
		default:
			l.Links++
		}
		if len(l.Entries) < listedEntries {
			l.Entries = append(l.Entries, e)
		} else {
			l.More++
		}
		return nil
	})
	l.Format = format
	if err != nil {
		return l, err
	}
	for i, ok := range hit {
		if !ok {
			l.Unmatched = append(l.Unmatched, selected[i])
		}
	}
	return l, nil
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// CheckFormat checks that the file is an archive of the format and has a readable first entry. restic dumps the content
// of a file as it is, not as an archive, when the path names a file; this tells such an export from an archive.
func CheckFormat(name, format string) error {
	src, got, closeFn, err := openArchive(name)
	if err != nil {
		return err
	}
	defer closeFn()
	if got != format {
		return fmt.Errorf("the tool wrote no %s archive; export a folder, not a single file", format)
	}
	if _, _, err := src.Next(); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("the tool wrote no %s archive (%v); export a folder, not a single file", format, err)
	}
	return nil
}
