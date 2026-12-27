package persistence

import (
	"crypto/md5" //nolint:gosec // dpkg keeps MD5 only
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// Largest files that are read.
const (
	maxTextFile = 1 << 20
	maxUserFile = 256 << 10
	maxLibrary  = 64 << 20
)

// errNotRead is a file that is there and is not read: no regular file, too large or not the user's own.
var errNotRead = errors.New("the file is not read")

func (s *Scanner) root() string {
	if s.Root == "" {
		return "/"
	}
	return s.Root
}

// open opens a folder of the host level by level and follows no link. at is the link in the way when the error is
// nofollow.ErrLink.
func (s *Scanner) open(dir string) (d *nofollow.Dir, at string, err error) {
	d, err = nofollow.Open(s.root(), strings.TrimPrefix(path.Clean(dir), "/"))
	var no *nofollow.Error
	if errors.As(err, &no) {
		at = strings.TrimPrefix(no.Path, s.Root)
	}
	return d, at, err
}

// names lists a folder, sorted; more says that it holds more than limit names and the list ends early.
func names(d *nofollow.Dir, limit int) (list []string, more bool, err error) {
	f, err := d.File()
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	list, err = f.Readdirnames(limit + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if len(list) > limit {
		list, more = list[:limit], true
	}
	slices.Sort(list)
	return list, more, err
}

// read returns the content of a regular file up to limit. It never waits: a pipe or a device is not opened, and one that
// is swapped in between does not block and is dropped. may decides on the opened file whether it is read.
func read(d *nofollow.Dir, name string, limit int64, may func(*syscall.Stat_t) bool) ([]byte, error) {
	info, err := d.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode.IsRegular() {
		return nil, errNotRead
	}
	f, err := d.OpenFile(name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.Mode().IsRegular() || fi.Size() > limit || may != nil && !may(st) {
		return nil, errNotRead
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, errNotRead
	}
	return data, err
}

// readPath reads a file by its path without following a link.
func (s *Scanner) readPath(file string, limit int64) ([]byte, error) {
	d, _, err := s.open(path.Dir(file))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return read(d, path.Base(file), limit, nil)
}

// entry is what a folder tells about one of its names, without following a link.
type entry struct {
	mode uint32
	uid  uint32
	// written is the time of the last change of the file, its owner or its name. Unlike the time of the content it cannot
	// be set.
	written time.Time
	// target is the text of a link.
	target string
}

func (e entry) is(kind uint32) bool { return e.mode&unix.S_IFMT == kind }

// entry describes the name in the opened folder; file is its path.
func (s *Scanner) entry(d *nofollow.Dir, file string) (entry, error) {
	f, err := d.File()
	if err != nil {
		return entry{}, err
	}
	defer f.Close()
	var st unix.Stat_t
	if err := unix.Fstatat(int(f.Fd()), path.Base(file), &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return entry{}, err
	}
	e := entry{mode: st.Mode, uid: s.uidOf(file, st.Uid), written: time.Unix(st.Ctim.Unix())}
	if e.is(unix.S_IFLNK) {
		e.target, err = d.Readlink(path.Base(file))
	}
	return e, err
}

// stat is entry for a path whose folder is not open.
func (s *Scanner) stat(file string) (entry, error) {
	d, _, err := s.open(path.Dir(file))
	if err != nil {
		return entry{}, err
	}
	defer d.Close()
	return s.entry(d, file)
}

func (s *Scanner) uidOf(file string, uid uint32) uint32 {
	if s.uid != nil {
		return s.uid(file, uid)
	}
	return uid
}

// follow is the end of a chain of links that begins at file. It goes only through links of root: a user could lead one to
// any file of the host.
func (s *Scanner) follow(file string) string {
	for range 8 {
		e, err := s.stat(s.merged(file))
		if err != nil || !e.is(unix.S_IFLNK) || e.uid != 0 {
			break
		}
		file = leadsTo(file, e.target)
	}
	return file
}

// leadsTo is the path a link at file with the text to names.
func leadsTo(file, to string) string {
	if path.IsAbs(to) {
		return path.Clean(to)
	}
	return path.Join(path.Dir(file), to)
}

// merged turns /lib/x into /usr/lib/x where /lib is a link into /usr, since nothing here follows it.
func (s *Scanner) merged(file string) string {
	top, _, _ := strings.Cut(strings.TrimPrefix(file, "/"), "/")
	if to, err := os.Readlink(s.Root + "/" + top); err == nil && strings.TrimPrefix(to, "/") == "usr/"+top {
		return "/usr" + file
	}
	return file
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// sums keeps the checksums of the content of the file that runs.
func (f *found) sums(data []byte) {
	m := md5.Sum(data) //nolint:gosec // compared with the checksum of dpkg
	f.md5, f.sha256 = hex.EncodeToString(m[:]), sum(data)
}

// masked is the trace with its names fit to leave the helper.
func (f found) masked() Trace {
	t := f.Trace
	t.Path, t.User, t.Target = mask(t.Path), mask(t.User), mask(t.Target)
	return t
}

// mask replaces every character a terminal would act on, and every byte that is no text, by its number, and cuts what is
// too long; the checksum behind a cut keeps two long names apart.
func mask(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 || !unicode.IsPrint(r) {
			for _, c := range []byte(s[i : i+size]) {
				fmt.Fprintf(&b, `\x%02x`, c)
			}
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	out := b.String()
	if len(out) <= maxFieldBytes {
		return out
	}
	tail := "..." + sum([]byte(s))[:16]
	cut := maxFieldBytes - len(tail)
	for !utf8.RuneStart(out[cut]) {
		cut--
	}
	return out[:cut] + tail
}
