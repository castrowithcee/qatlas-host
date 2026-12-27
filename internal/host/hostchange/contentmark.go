package hostchange

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"golang.org/x/sys/unix"
)

// contentMark tells the content a change writes to a file without giving anything about it away but its length. The
// content of file.write can be a password, and from a plain checksum in the journal a short one could be found by trying,
// so every sum needs the key of the host (contentkey.go). It also covers the path and a random salt: a mark holds for one
// file of one change only, and two marks do not show that two contents are equal.
//
// The sums are those of the parts of the content, because a write in place that stops halfway leaves some parts new and
// some old. The parts end where such a write can stop: at every multiple of Part, which is one of the page size, at the
// length of the content (Size) and at the length the file had before (Before).
type contentMark struct {
	Salt   []byte `json:"salt"`
	Part   int64  `json:"part"`
	Size   int64  `json:"size"`
	Before int64  `json:"before"`
	// Key tells whether a key is the one of the mark.
	Key  []byte   `json:"key"`
	Sums [][]byte `json:"sums"`
}

const (
	markPart = 4096
	// maxMarkParts bounds the journal entry. shortcut: above 64 MiB a part is longer than a page, so a write that stopped
	// within one is not told; more parts if such files are ever replaced with a deadline.
	maxMarkParts = 16384
)

// fdReader reads an open file without moving its offset.
type fdReader int

func (fd fdReader) ReadAt(p []byte, off int64) (int, error) {
	for {
		n, err := unix.Pread(int(fd), p, off)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err == nil && n < len(p) {
			err = io.EOF
		}
		return max(n, 0), err
	}
}

// newMark makes the mark of a content for the file at path, which holds before bytes until then.
func newMark(key []byte, path string, content io.ReaderAt, size, before int64) (*contentMark, error) {
	m := &contentMark{Salt: make([]byte, sha256.Size), Part: markPart, Size: size, Before: before}
	if _, err := rand.Read(m.Salt); err != nil {
		return nil, err
	}
	for size/m.Part > maxMarkParts {
		m.Part *= 2
	}
	m.Key = m.sum(key, path, -1, nil)
	return m, m.eachPart(size, func(_ int, from, to int64) error {
		data, err := readPart(content, from, to)
		m.Sums = append(m.Sums, m.sum(key, path, from, data))
		return err
	})
}

func readPart(r io.ReaderAt, from, to int64) ([]byte, error) {
	data := make([]byte, to-from)
	n, err := io.ReadFull(io.NewSectionReader(r, from, to-from), data)
	if err != nil {
		return nil, fmt.Errorf("the content ended after %d bytes: %w", from+int64(n), err)
	}
	return data, nil
}

// sum is the checksum of the part of the content that begins at from; -1 stands for the key alone.
func (m *contentMark) sum(key []byte, path string, from int64, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	head := append([]byte("qhost content mark 1\x00"), m.Salt...)
	for _, n := range []int64{int64(len(path)), m.Size, from, int64(len(data))} {
		head = binary.BigEndian.AppendUint64(head, uint64(n))
	}
	h.Write(append(head, path...))
	h.Write(data)
	return h.Sum(nil)
}

// eachPart calls do for the parts up to end in order.
func (m *contentMark) eachPart(end int64, do func(i int, from, to int64) error) error {
	for i, from := 0, int64(0); from < end; i++ {
		to := min(from-from%m.Part+m.Part, end)
		for _, l := range []int64{m.Size, m.Before} {
			if l > from {
				to = min(to, l)
			}
		}
		if err := do(i, from, to); err != nil {
			return err
		}
		from = to
	}
	return nil
}

func (m *contentMark) usable() bool {
	if m == nil {
		return true
	}
	if len(m.Salt) != sha256.Size || m.Part < markPart || m.Part%markPart != 0 || m.Size < 0 || m.Before < 0 || len(m.Key) != sha256.Size {
		return false
	}
	if m.Size/m.Part > maxMarkParts {
		return false
	}
	n := 0
	_ = m.eachPart(m.Size, func(int, int64, int64) error { n++; return nil })
	return n == len(m.Sums) && !slices.ContainsFunc(m.Sums, func(s []byte) bool { return len(s) != sha256.Size })
}

var errOtherContent = errors.New("another content")

// tells says that the open file, of size bytes, holds the content of the mark. With old, the content before the change, it
// also accepts what a write of the one over the other leaves when it stops halfway.
func (m *contentMark) tells(key []byte, path string, now io.ReaderAt, size int64, old []byte) (bool, error) {
	if old == nil && size != m.Size || size < min(m.Size, m.Before) || size > max(m.Size, m.Before) ||
		size%m.Part != 0 && size != m.Size && size != m.Before {
		return false, nil
	}
	err := m.eachPart(size, func(i int, from, to int64) error {
		data, err := readPart(now, from, to)
		switch {
		case err != nil:
			return err
		case i < len(m.Sums) && hmac.Equal(m.sum(key, path, from, data), m.Sums[i]):
			return nil
		case to <= int64(len(old)) && bytes.Equal(data, old[from:to]):
			return nil
		}
		return errOtherContent
	})
	if errors.Is(err, errOtherContent) {
		return false, nil
	}
	return err == nil, err
}

// setMark records the mark of the content that the change writes.
func (st *fileState) setMark(ctx context.Context, content io.ReaderAt, size int64) error {
	if looksOnly(ctx) {
		return nil // a mark needs the key of the host, which this would make
	}
	key, err := contentKeyOf(ctx, true)
	if err != nil {
		return err
	}
	st.Mark, err = newMark(key, st.Path, content, size, int64(len(st.Content)))
	return err
}

// sealMarked records the file as the change left it, also where another content reached it than the planned one.
func (st *fileState) sealMarked(ctx context.Context) (json.RawMessage, error) {
	after, err := resultOf(st.Path)
	if err != nil {
		return nil, err
	}
	st.After = &after
	if after.Exists {
		if err := st.markFile(ctx, st.Path); err != nil {
			return nil, err
		}
	}
	return st.journaled()
}

// markFile records the mark of the content of the file src.
func (st *fileState) markFile(ctx context.Context, src string) error {
	fd, dir, err := openRegular(src, unix.O_RDONLY)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	defer unix.Close(fd)
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return err
	}
	if err := st.setMark(ctx, fdReader(fd), stat.Size); err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}
	return nil
}

// journaled is the state for the journal, which must not hold a plain checksum of a marked content.
func (st fileState) journaled() (json.RawMessage, error) {
	if st.Mark != nil && st.After != nil {
		after := *st.After
		after.SHA256 = ""
		st.After = &after
	}
	return json.Marshal(st)
}

// markedFile completes the definition of an action whose plan is one of planFileWriteWith or planReplace.
func markedFile(d Definition) Definition {
	d.Inverse = inverseFileWrite
	d.Reveal = cutOff(func(ctx context.Context, st *fileState) error {
		if st.After == nil { // the write itself failed just now
			return nil
		}
		return st.reveal(ctx, false)
	})
	d.CutOff = cutOff(func(ctx context.Context, st *fileState) error { return st.reveal(ctx, true) })
	return d
}

// reveal fills in the checksum of After from the file as it is, if the mark tells that the change wrote it; half accepts
// what a write that stopped halfway leaves. Any other file gets a checksum that nothing has, so that the restore names it
// and leaves it. It refuses when the key that would tell is missing or another one.
func (st *fileState) reveal(ctx context.Context, half bool) error {
	if st.Mark == nil { // an entry of an earlier release
		return nil
	}
	dir, name, err := openParentDir(st.Path)
	if errors.As(err, new(missingFolderError)) {
		st.After = &fileResult{}
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	fd, meta, err := openFileAt(dir, name, st.Path, unix.O_RDONLY)
	if errors.Is(err, errNoEntry) {
		st.After = &fileResult{}
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	sum, err := hashFD(fd)
	if err != nil {
		return fmt.Errorf("read %s: %w", st.Path, err)
	}
	ours := st.Existed && sum == sha256Hex(st.Content)
	if !ours {
		if ours, err = st.markTells(ctx, fd, half); err != nil {
			return err
		}
	}
	if st.After == nil || st.After.Meta == nil {
		st.After = &fileResult{Exists: true, Meta: &meta}
	}
	st.After.SHA256 = sum
	if !ours {
		st.After = st.After.foreign()
	}
	return nil
}

func (st *fileState) markTells(ctx context.Context, fd int, half bool) (bool, error) {
	key, err := contentKeyOf(ctx, false)
	if err == nil && !hmac.Equal(st.Mark.sum(key, st.Path, -1, nil), st.Mark.Key) {
		err = errors.New("the key of this host is another one than then")
	}
	if err != nil {
		return false, Refusef("%s is left as it is, because qhost cannot tell whether it is still the file of the change: %v", st.Path, err)
	}
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return false, err
	}
	var old []byte
	if half && st.Existed {
		old = append([]byte{}, st.Content...)
	}
	ours, err := st.Mark.tells(key, st.Path, fdReader(fd), stat.Size, old)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", st.Path, err)
	}
	return ours, nil
}
