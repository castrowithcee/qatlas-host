package service

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

const (
	removalsDir     = "removals"
	removalFormat   = 1
	maxRemovalBytes = 1 << 20
)

// removalRecord is what an unfinished removal has to remember, because the folder, the compose files and the entry
// of the stack that tell it go on the way. It exists from just before the first change until the caller reports that
// everything is done.
type removalRecord struct {
	Format  int       `json:"format"`
	Stack   string    `json:"stack"`
	Started time.Time `json:"started"`
	// Source is the id of the source, Folder the folder of the stack in it. DeletesFolder is false when another
	// stack has the folder.
	Source        string `json:"source"`
	Folder        string `json:"folder"`
	DeletesFolder bool   `json:"deletes_folder"`
	// Entries are the names at the root of the source that are the stack's, for a stack at the root.
	Entries []string `json:"entries,omitempty"`
	// Commit is the commit that deleted the folder, "" until it is on the branch.
	Commit string `json:"commit,omitempty"`
	// ExternalVolumes and ExternalNetworks are what the compose files declared external.
	ExternalVolumes  []string                `json:"external_volumes,omitempty"`
	ExternalNetworks []string                `json:"external_networks,omitempty"`
	Ports            []control.PublishedPort `json:"ports,omitempty"`
}

// removalRecords keeps the records below the state directory, a file per stack.
type removalRecords struct{ stateDir string }

func (s removalRecords) path(stack string) string {
	return filepath.Join(s.stateDir, removalsDir, stack+".json")
}

// open opens the folder of the records; fs.ErrNotExist when there is none.
func (s removalRecords) open(stack string) (*nofollow.Dir, error) {
	if !backup.ValidStack(stack) {
		return nil, errors.New("the stack name cannot name a file")
	}
	return nofollow.Open(filepath.Clean(s.stateDir), removalsDir)
}

// load returns the record of the stack, nil when no removal is unfinished.
func (s removalRecords) load(stack string) (*removalRecord, error) {
	d, err := s.open(stack)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer d.Close()
	f, err := d.OpenFile(stack+".json", os.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRemovalBytes))
	if err != nil {
		return nil, err
	}
	if err := formatnum.CheckJSON(s.path(stack), "format", data, removalFormat); err != nil {
		return nil, err
	}
	r, err := strictDecode[removalRecord](data)
	if err != nil || r.Stack != stack || !stackFolderShape(r.Folder) {
		return nil, errors.New(s.path(stack) + ": the file is damaged; it is left unchanged, move it aside to start afresh")
	}
	return &r, nil
}

// save replaces the record atomically and flushes it, because the steps after it destroy what it tells.
func (s removalRecords) save(r removalRecord) error {
	r.Format = removalFormat
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if !backup.ValidStack(r.Stack) {
		return errors.New("the stack name cannot name a file")
	}
	state, err := nofollow.Open(filepath.Clean(s.stateDir), "")
	if err != nil {
		return err
	}
	defer state.Close()
	d, err := state.MkdirSub(removalsDir, 0o700)
	if err != nil {
		return err
	}
	defer d.Close()
	f, err := d.CreateTemp("."+r.Stack+".*.tmp", 0o600)
	if err != nil {
		return err
	}
	tmp := filepath.Base(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = d.Rename(tmp, r.Stack+".json")
	}
	if err != nil {
		_ = d.Remove(tmp)
		return err
	}
	return errors.Join(d.Sync(), state.Sync())
}

// drop deletes the record of the stack; a missing one is no error.
func (s removalRecords) drop(stack string) error {
	d, err := s.open(stack)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Remove(stack + ".json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return d.Sync()
}
