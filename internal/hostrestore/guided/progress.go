package guided

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-kit/filelock"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// DefaultDir holds the progress, readable by root only. No restore writes it and no regular backup saves it unless a
// person adds it; the file names its host besides, so a copy on another one is refused.
const DefaultDir = "/var/lib/qhost-host/restore-host"

const (
	progressFile   = "progress.json"
	progressFormat = 1
	// editLock guards a change of the file, runLock is held by a step while it runs: the kernel frees it when the
	// process dies.
	editLock = "edit.lock"
	runLock  = "run.lock"

	maxProgressFile = 8 << 20
	maxResults      = 400
	maxIDs          = 5000
	maxChanges      = 50
	maxID           = 4096
	maxText         = 1000
)

// ErrUnusable marks progress that cannot be used: damaged, of another format or of another server. It is never changed;
// Discard removes it.
var ErrUnusable = errors.New("the progress of the guided restore cannot be used")

// progress is the content of the file. It never holds a key, a passphrase or an access.
type progress struct {
	Format int `json:"format"`
	// Host tells this server from another one without naming it.
	Host     string    `json:"host"`
	Target   string    `json:"target"`
	Snapshot string    `json:"snapshot"`
	Started  time.Time `json:"started"`
	// Boot is the boot of the server in which a step last changed something.
	Boot  string         `json:"boot,omitempty"`
	Steps map[ID]*record `json:"steps"`
}

// record is what became of a step; one that never ran has none.
type record struct {
	State   State                 `json:"state"`
	Choice  hostrestore.Selection `json:"choice,omitzero"`
	Started time.Time             `json:"started,omitzero"`
	Ended   time.Time             `json:"ended,omitzero"`
	// Entries are the journal entries of its change: more than one when it ran again while a change waited for its
	// confirmation.
	Entries []string `json:"entries,omitempty"`
	// Again says that the last run did not come through, so the confirmation of an earlier change ends nothing.
	Again   bool     `json:"again,omitempty"`
	Cause   Cause    `json:"cause,omitempty"`
	Error   string   `json:"error,omitempty"`
	Counts  Counts   `json:"counts,omitzero"`
	Results []Result `json:"results,omitempty"`

	// entry and revertAt are what the journal says now.
	entry      string
	revertAt   time.Time
	unfinished bool
}

func (p *progress) validate() error {
	if !backuptarget.ValidName(p.Target) || !backuptarget.ValidSnapshot(p.Snapshot) {
		return errors.New("it names no backup target and snapshot")
	}
	for id, r := range p.Steps {
		step, ok := Lookup(id)
		if !ok || r == nil {
			return errors.New("it holds an unknown step")
		}
		if err := r.validate(step); err != nil {
			return fmt.Errorf("step %s: %w", id, err)
		}
	}
	return nil
}

func (r *record) validate(s Step) error {
	texts := []string{r.Error}
	for _, x := range r.Results {
		texts = append(texts, x.ID, x.Kind, x.Name, x.Status, x.Reason)
	}
	switch {
	case !slices.Contains([]State{Open, Running, Done, Skipped, Failed, Waiting}, r.State):
		return errors.New("unknown state")
	case r.State == Waiting && (!s.Deadline || len(r.Entries) == 0):
		return errors.New("it waits for nothing")
	case r.Cause != "" && !slices.Contains(causes, r.Cause):
		return errors.New("unknown cause")
	case slices.ContainsFunc(r.Entries, func(id string) bool { return !hostchange.ValidID(id) }):
		return errors.New("a journal entry without a valid id")
	case len(r.Entries) > maxChanges || len(r.Choice.Skip)+len(r.Choice.Add) > maxIDs || len(r.Results) > maxResults:
		return errors.New("too many entries")
	case !plain(append(append(texts, r.Choice.Skip...), r.Choice.Add...)):
		return errors.New("a text that is too long or not printable")
	}
	return nil
}

// plain reports texts that a terminal shows as they are.
func plain(texts []string) bool {
	return !slices.ContainsFunc(texts, func(s string) bool {
		return len(s) > maxID || slices.ContainsFunc([]rune(s), func(r rune) bool { return !unicode.IsPrint(r) })
	})
}

// store reads and writes the progress in its folder.
type store struct {
	dir, host string
	mark      func(pending bool) error
}

func (s store) path() string { return filepath.Join(s.dir, progressFile) }

func (s store) unusable(why error) error {
	return fmt.Errorf("%w: %s: %w", ErrUnusable, s.path(), why)
}

// open opens the folder and refuses one that others can open or that belongs to somebody else. Without create a missing
// one is fs.ErrNotExist.
func (s store) open(create bool) (*nofollow.Dir, error) {
	if create {
		if err := os.MkdirAll(filepath.Dir(s.dir), 0o700); err != nil {
			return nil, err
		}
	}
	parent, err := nofollow.Open(filepath.Dir(s.dir), "")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	var dir *nofollow.Dir
	if create {
		dir, err = parent.MkdirSub(filepath.Base(s.dir), 0o700)
	} else {
		dir, err = parent.Sub(filepath.Base(s.dir))
	}
	if err != nil {
		return nil, err
	}
	if err := errors.Join(closed(parent, 0o022), closed(dir, 0o077)); err != nil {
		_ = dir.Close()
		return nil, s.unusable(err)
	}
	return dir, nil
}

// closed refuses a folder of another user or one that gives others a right of deny.
func closed(dir *nofollow.Dir, deny fs.FileMode) error {
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != unix.Geteuid() || info.Mode().Perm()&deny != 0 {
		return fmt.Errorf("the folder %s belongs to another user or is open to others", dir.Path())
	}
	return nil
}

// load reads the progress; nil means that there is none.
func (s store) load() (*progress, error) {
	dir, err := s.open(false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return s.loadIn(dir)
}

func (s store) loadIn(dir *nofollow.Dir) (*progress, error) {
	info, err := dir.Lstat(progressFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil && (!info.Mode.IsRegular() || int(info.UID) != unix.Geteuid() || info.Mode.Perm()&0o077 != 0) {
		err = errors.New("it is no file of root that only root can open")
	}
	var data []byte
	if err == nil {
		data, err = readBounded(dir)
	}
	if err == nil {
		err = formatnum.CheckJSON(s.path(), "format", data, progressFormat)
	}
	if err != nil {
		return nil, s.unusable(err)
	}
	return s.parse(data)
}

func readBounded(dir *nofollow.Dir) ([]byte, error) {
	f, err := dir.OpenFile(progressFile, unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxProgressFile+1))
	if err == nil && len(data) > maxProgressFile {
		err = errors.New("it is too large")
	}
	return data, err
}

// parse reads the file strictly. Its errors never quote it.
func (s store) parse(data []byte) (*progress, error) {
	var p progress
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || dec.Decode(new(struct{})) != io.EOF {
		return nil, s.unusable(errors.New("it is damaged"))
	}
	if err := p.validate(); err != nil {
		return nil, s.unusable(err)
	}
	if p.Host != s.host {
		return nil, s.unusable(errors.New("it comes from another server"))
	}
	if p.Steps == nil {
		p.Steps = map[ID]*record{}
	}
	return &p, nil
}

// save writes the file whole next to its place and moves it over.
func (s store) save(dir *nofollow.Dir, p *progress) error {
	p.Format, p.Host = progressFormat, s.host
	if err := p.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", " ")
	if err != nil {
		return err
	}
	tmp, err := dir.CreateTemp(".progress-*", 0o600)
	if err != nil {
		return err
	}
	name := filepath.Base(tmp.Name())
	_, err = tmp.Write(append(data, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = dir.Rename(name, progressFile)
	}
	if err != nil {
		_ = dir.Remove(name)
		return err
	}
	if err := dir.Sync(); err != nil {
		return err
	}
	// Read takes the marker away again once nothing is left to do.
	return s.mark(true)
}

// edit changes the progress under its lock. change gets nil when there is none and answers what to store.
func (s store) edit(change func(p *progress) (*progress, error)) error {
	dir, err := s.open(true)
	if err != nil {
		return err
	}
	defer dir.Close()
	unlock, err := hold(dir, editLock)
	if err != nil {
		return err
	}
	defer unlock()
	p, err := s.loadIn(dir)
	if err != nil {
		return err
	}
	if p, err = change(p); err != nil {
		return err
	}
	return s.save(dir, p)
}

// discard removes the folder with the progress, also one that cannot be read or that others can open. It follows no
// link.
func (s store) discard() error {
	if running, err := s.running(); err == nil && running {
		return hostchange.Argf("a step runs right now; wait until it ends")
	}
	parent, err := nofollow.Open(filepath.Dir(s.dir), "")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer parent.Close()
	return errors.Join(parent.RemoveAll(filepath.Base(s.dir)), parent.Sync())
}

// hold waits for a lock in the folder; the returned function frees it.
func hold(dir *nofollow.Dir, name string) (func(), error) {
	f, err := dir.OpenFile(name, unix.O_CREAT|unix.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := filelock.Lock(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}

// running reports that a step holds the lock of a run.
func (s store) running() (bool, error) {
	dir, err := s.open(false)
	if err != nil {
		return false, err
	}
	defer dir.Close()
	f, err := dir.OpenFile(runLock, unix.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	err = unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return true, nil
	}
	return false, err
}
