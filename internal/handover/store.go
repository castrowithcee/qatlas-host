// Package handover keeps the handovers of stacks to other hosts below the state directory of a deploy service: a private
// folder each, with its record, the encrypted archive, the private key of the target and the lock of the work in progress.
// It knows both sides of a handover, the states they go through and who may ask for what. What it needs of the stacks and
// the proposals it takes through interfaces.
package handover

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// DirName is the folder of the handovers below the state directory.
const DirName = "handover"

// The files of a handover in its folder.
const (
	recordFile = "record.json"
	// ArchiveFile is the encrypted archive.
	ArchiveFile  = "stack.tar.age"
	identityFile = "identity"
	lockFile     = "lock"
)

const (
	// recordFormat is the format number of record.json.
	recordFormat   = 1
	maxRecordBytes = 64 << 10
)

// cacheTag marks the folder of the handovers as one that a backup leaves out: the private keys never leave the host.
const (
	cacheTagFile = "CACHEDIR.TAG"
	cacheTag     = "Signature: 8a477f597d28d172789f06886806bc55\n"
)

// record is one side of a handover. The private key is never in it.
type record struct {
	Format int    `json:"format"`
	ID     string `json:"id"`
	Side   string `json:"side"`
	State  string `json:"state"`
	// UID and Station are the control station that began the handover. Gone says that its coupling ended, so nobody owns it.
	UID     uint32 `json:"uid"`
	Station string `json:"station"`
	Gone    bool   `json:"gone,omitempty"`
	Stack   string `json:"stack"`
	// Peer is the name the station has for the other host.
	Peer      string    `json:"peer"`
	Recipient string    `json:"recipient"`
	Created   time.Time `json:"created"`
	Expires   time.Time `json:"expires"`
	Closed    time.Time `json:"closed,omitzero"`
	// Proposal is the latest proposal. Untidy says that files or an open proposal may be left that the state has no use for.
	Proposal string `json:"proposal,omitempty"`
	Untidy   bool   `json:"untidy,omitempty"`
	// Size and SHA256 are those of the archive, Received is how much of it the target has, and Sum the state of the
	// checksum over that much.
	Size     int64  `json:"size,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	Received int64  `json:"received,omitempty"`
	Sum      []byte `json:"sum,omitempty"`
	// Receipt is the receipt on the target, ReceiptSHA256 its checksum on the source.
	Receipt       string `json:"receipt,omitempty"`
	ReceiptSHA256 string `json:"receipt_sha256,omitempty"`
	// EndSHA256 is the checksum of the secret of the end on the source and EndSeal that secret encrypted for the recipient;
	// EndProof is the secret on the target.
	EndSHA256 string `json:"end_sha256,omitempty"`
	EndSeal   []byte `json:"end_seal,omitempty"`
	EndProof  string `json:"end_proof,omitempty"`
	// Ran says the stack ran before the export and StoppedAt is the time of the stopped mark the export left.
	Ran       bool      `json:"ran,omitempty"`
	StoppedAt time.Time `json:"stopped_at,omitzero"`
	// Began is when the work in progress began. End says that the handover ends as soon as the export does.
	Began time.Time `json:"began,omitzero"`
	End   bool      `json:"end,omitempty"`
	// After is the state HandoverReturning goes on to, Tries and Tried are the starts that failed.
	After string    `json:"after,omitempty"`
	Tries int       `json:"tries,omitempty"`
	Tried time.Time `json:"tried,omitzero"`
	Note  string    `json:"note,omitempty"`
}

// store is the folder of the handovers. Every access goes through nofollow, so a link in it leads nowhere.
type store struct{ stateDir string }

func (s store) dir(id string) string { return filepath.Join(s.stateDir, DirName, id) }

func (s store) open(id string) (*nofollow.Dir, error) {
	if !control.ValidHandoverID(id) {
		return nil, fs.ErrNotExist
	}
	return nofollow.Open(filepath.Clean(s.stateDir), filepath.Join(DirName, id))
}

// create makes the folder of a new handover with its lock and, when identity is not empty, the private key.
func (s store) create(id, identity string) error {
	state, err := nofollow.Open(filepath.Clean(s.stateDir), "")
	if err != nil {
		return err
	}
	defer state.Close()
	all, err := state.MkdirSub(DirName, 0o700)
	if err != nil {
		return err
	}
	defer all.Close()
	if err := writeNew(all, cacheTagFile, cacheTag); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if _, err := all.Lstat(id); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(fs.ErrExist, err)
	}
	d, err := all.MkdirSub(id, 0o700)
	if err != nil {
		return err
	}
	defer d.Close()
	err = writeNew(d, lockFile, "")
	if err == nil && identity != "" {
		err = writeNew(d, identityFile, identity+"\n")
	}
	if err != nil {
		return errors.Join(err, all.RemoveAll(id))
	}
	return errors.Join(d.Sync(), all.Sync())
}

func writeNew(d *nofollow.Dir, name, content string) error {
	f, err := d.Create(name, 0o600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, content)
	return errors.Join(err, f.Sync(), f.Close())
}

// load reads the record id; fs.ErrNotExist when there is none.
func (s store) load(id string) (record, error) {
	d, err := s.open(id)
	if err != nil {
		return record{}, err
	}
	defer d.Close()
	data, err := readFile(d, recordFile, maxRecordBytes)
	if err != nil {
		return record{}, err
	}
	path := filepath.Join(s.dir(id), recordFile)
	if err := formatnum.CheckJSON(path, "format", data, recordFormat); err != nil {
		return record{}, err
	}
	var r record
	if err := control.DecodeStrict(data, &r); err != nil || r.ID != id || transitions[r.Side][r.State] == nil {
		return record{}, errors.New(path + ": the file is damaged; it is left unchanged, move its folder aside to go on without it")
	}
	return r, nil
}

func readFile(d *nofollow.Dir, name string, limit int64) ([]byte, error) {
	f, err := openRegular(d, name, os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// save replaces the record atomically and flushes it.
func (s store) save(r record) error {
	r.Format = recordFormat
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	d, err := s.open(r.ID)
	if err != nil {
		return err
	}
	defer d.Close()
	const tmp = recordFile + ".tmp"
	if err := d.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeNew(d, tmp, string(data)); err != nil {
		return err
	}
	if err := d.Rename(tmp, recordFile); err != nil {
		return errors.Join(err, d.Remove(tmp))
	}
	return d.Sync()
}

// identity reads the private key of the target.
func (s store) identity(id string) (string, error) {
	d, err := s.open(id)
	if err != nil {
		return "", err
	}
	defer d.Close()
	data, err := readFile(d, identityFile, maxRecordBytes)
	return strings.TrimSpace(string(data)), err
}

// drop deletes the archive and the private key.
func (s store) drop(id string) error {
	d, err := s.open(id)
	if err != nil {
		return err
	}
	defer d.Close()
	return errors.Join(d.RemoveAll(ArchiveFile), d.RemoveAll(identityFile), d.Sync())
}

// archive opens the archive with the os flags flag; with os.O_CREATE it may be new.
func (s store) archive(id string, flag int) (*os.File, error) {
	d, err := s.open(id)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return openRegular(d, ArchiveFile, flag)
}

func openRegular(d *nofollow.Dir, name string, flag int) (*os.File, error) {
	f, err := d.OpenFile(name, flag|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 {
		_ = f.Close()
		return nil, fmt.Errorf("%s is no regular file of its own: %w", name, errors.Join(err, fs.ErrInvalid))
	}
	return f, nil
}

// folder opens the folder of a handover by the path HandoverWork.Dir names, following no link below the state directory.
func folder(dir string) (*nofollow.Dir, error) {
	return store{filepath.Dir(filepath.Dir(filepath.Clean(dir)))}.open(filepath.Base(dir))
}

// OpenArchive opens the archive in the folder dir of a handover with the os flags flag. The folder may belong to the user
// of a rootless engine, so no link is followed and the file must be a regular one without a second name.
func OpenArchive(dir string, flag int) (*os.File, error) {
	d, err := folder(dir)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return openRegular(d, ArchiveFile, flag)
}

// Hold takes the lock of the work on the handover in dir until release is called or the process ends. An error says that
// another process works on it.
func Hold(dir string) (release func(), err error) {
	d, err := folder(dir)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	f, err := openRegular(d, lockFile, os.O_RDWR)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock the handover: %w", err)
	}
	return func() { _ = f.Close() }, nil
}

// remove deletes the handover with its folder.
func (s store) remove(id string) error {
	all, err := nofollow.Open(filepath.Clean(s.stateDir), DirName)
	if err != nil {
		return err
	}
	defer all.Close()
	return all.RemoveAll(id)
}

// all reads every record, the newest first. A folder without a readable one is named in the second result; one without any
// is what a crash left of a handover that never began, and is deleted.
func (s store) all() ([]record, []control.UnreadableInfo, error) {
	dir, err := nofollow.Open(filepath.Clean(s.stateDir), DirName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer dir.Close()
	names, err := dir.Names()
	if err != nil {
		return nil, nil, err
	}
	var out []record
	var bad []control.UnreadableInfo
	for _, id := range names {
		if !control.ValidHandoverID(id) {
			continue
		}
		r, err := s.load(id)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := dir.RemoveAll(id); err != nil {
				return nil, nil, err
			}
		case err != nil:
			bad = append(bad, control.UnreadableInfo{File: s.dir(id), Error: err.Error()})
		default:
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b record) int {
		if c := b.Created.Compare(a.Created); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, bad, nil
}
