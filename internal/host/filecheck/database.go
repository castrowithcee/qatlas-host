package filecheck

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// A database of AIDE is a text, mostly compressed: a line @@db_spec with the names of the fields, one line of values for each
// file and @@end_db. Names and links are percent-encoded.

// spec are the names of the fields of a database, record the values of one file in the same order.
type (
	spec   []string
	record []string
)

// maxLine bounds a line: a path and the target of a link, each with every byte encoded, and some checksums.
const maxLine = 64 << 10

func (s spec) of(r record, field string) string {
	if i := slices.Index(s, field); i >= 0 && i < len(r) {
		return r[i]
	}
	return ""
}

// readDatabase hands the fields and then every file of the database at path to the functions. A database without its end is
// one that a run left behind when it was cut off, and an error.
func readDatabase(path string, head func(spec) error, each func(key string, r record) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = bufio.NewReader(f)
	if magic, _ := r.(*bufio.Reader).Peek(2); string(magic) == "\x1f\x8b" {
		if r, err = gzip.NewReader(r); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, maxLine)
	p := parser{head: head, each: each}
	for !p.ended && err == nil && lines.Scan() {
		err = p.line(lines.Text())
	}
	if err == nil {
		err = lines.Err()
	}
	if err == nil && !p.ended {
		err = errors.New("no database of AIDE: its end is missing")
	}
	if err != nil && !errors.Is(err, errEnough) {
		return fmt.Errorf("%s: %w", path, err)
	}
	return err
}

type parser struct {
	head   func(spec) error
	each   func(key string, r record) error
	fields spec
	ended  bool
}

func (p *parser) line(line string) error {
	switch {
	case strings.HasPrefix(line, "@@db_spec "):
		if p.fields = strings.Fields(line)[1:]; len(p.fields) == 0 || p.fields[0] != "name" {
			return errors.New("no database of AIDE: it does not begin with the names of the files")
		}
		return p.head(p.fields)
	case line == "@@end_db" && p.fields != nil:
		p.ended = true
		return nil
	case line == "" || line[0] == '#' || strings.HasPrefix(line, "@@"):
		return nil
	}
	values := record(strings.Fields(line))
	if p.fields == nil || len(values) != len(p.fields) || !strings.HasPrefix(values[0], "/") {
		return errors.New("no database of AIDE: a line does not fit its fields")
	}
	return p.each(values[0], values)
}

// anyFields and anyFile are for who does not need the fields or the files.
func anyFields(spec) error         { return nil }
func anyFile(string, record) error { return nil }

var errEnough = errors.New("enough")

func databaseSpec(path string) (spec, error) {
	var out spec
	err := readDatabase(path, func(s spec) error { out = s; return errEnough }, anyFile)
	if errors.Is(err, errEnough) {
		err = nil
	}
	return out, err
}

// writer writes a database that AIDE reads as well.
type writer struct {
	f    *os.File
	z    *gzip.Writer
	to   string
	spec spec
	n    int
}

func newWriter(to string, s spec) (*writer, error) {
	f, err := os.OpenFile(to+tmpSuffix, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	w := &writer{f: f, z: gzip.NewWriter(f), to: to, spec: s}
	_, err = fmt.Fprintf(w.z, "@@begin_db\n# Written by qhost from databases of AIDE.\n@@db_spec %s\n", strings.Join(s, " "))
	return w, err
}

func (w *writer) add(r record) error {
	w.n++
	_, err := io.WriteString(w.z, strings.Join(r, " ")+"\n")
	return err
}

// finish puts the database in its place in one step, unless there was an error.
func (w *writer) finish(err error) error {
	if err == nil {
		_, err = io.WriteString(w.z, "@@end_db\n")
	}
	return finishFile(w.f, w.to, errors.Join(err, w.z.Close()))
}

// tmpSuffix marks a file that is being written. The name is fixed, so that removing the recipe finds one left behind.
const tmpSuffix = ".tmp"

func finishFile(f *os.File, to string, err error) error {
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), to)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	dir, err := os.Open(filepath.Dir(to))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

// compared are the fields of both databases that tell a change. The number of the inode and the list of the fields do not.
func compared(a, b spec) []string {
	return slices.DeleteFunc(slices.Clone(a), func(f string) bool {
		return f == "name" || f == "inode" || f == "attr" || !slices.Contains(b, f)
	})
}

type digest [16]byte

func (s spec) digest(r record, fields []string) digest {
	h := sha256.New()
	for _, f := range fields {
		fmt.Fprintf(h, "%s=%s\n", f, s.of(r, f))
	}
	return digest(h.Sum(nil))
}

// content names all that the record says about the file, whatever order the database has.
func (s spec) content(r record) string {
	d := s.digest(r, slices.Sorted(slices.Values(compared(s, s))))
	return hex.EncodeToString(d[:])
}

// entry is a record as far as this package judges it. A value that the database does not have is empty.
type entry struct {
	mode     uint32 // with the kind, as stat(2) has it
	uid, gid int
	link     string
	sha256   string // in hex
	// unread says that AIDE has no checksum of a plain file, which it could not read or which was being written.
	unread bool
}

func (s spec) entry(r record) entry {
	var e entry
	mode, _ := strconv.ParseUint(s.of(r, "perm"), 8, 32)
	e.mode = uint32(mode)
	e.uid, _ = strconv.Atoi(s.of(r, "uid"))
	e.gid, _ = strconv.Atoi(s.of(r, "gid"))
	// A "0" stands for no link, so a target that begins with one has another in front.
	if l := s.of(r, "lname"); l != "0" {
		e.link, _ = url.PathUnescape(strings.TrimPrefix(l, "0"))
	}
	e.unread = e.mode&unix.S_IFMT == unix.S_IFREG && s.of(r, "sha256") == "0"
	if sum, err := base64.StdEncoding.DecodeString(s.of(r, "sha256")); err == nil && len(sum) == sha256.Size {
		e.sha256 = hex.EncodeToString(sum)
	}
	return e
}
