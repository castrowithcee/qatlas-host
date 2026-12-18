package ownstation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// documentSchema is the format number of the document in the vault. The documents in it have numbers of their own.
const documentSchema = 1

// document is what the vault holds: the documents of the package pairings by their names.
type document struct {
	Schema    int                        `json:"schema"`
	Documents map[string]json.RawMessage `json:"documents"`
}

func encode(d document) ([]byte, error) {
	if d.Documents == nil {
		d.Documents = map[string]json.RawMessage{}
	}
	return json.Marshal(d)
}

// documents is the pairings.Storage in the vault. Each call reads the vault from the disk under the lock of the vault, so
// it sees what another process wrote and never writes over it.
type documents struct {
	v    *vault.Vault
	lock *folderLock
}

// Where implements pairings.Storage.
func (d *documents) Where(name string) string { return name + " in the vault " + d.v.Dir() }

// Read implements pairings.Storage.
func (d *documents) Read(name string) ([]byte, error) {
	var out []byte
	err := d.update(func(doc *document) error {
		out = bytes.Clone(doc.Documents[name])
		return vault.ErrNoChange
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("%s: %w", d.Where(name), fs.ErrNotExist)
	}
	return out, nil
}

// Change implements pairings.Storage.
func (d *documents) Change(name string, change func(old []byte) ([]byte, error)) error {
	err := d.update(func(doc *document) error {
		data, err := change(bytes.Clone(doc.Documents[name]))
		if errors.Is(err, pairings.ErrUnchanged) {
			return vault.ErrNoChange
		}
		if err != nil {
			return err
		}
		if doc.Documents == nil {
			doc.Documents = map[string]json.RawMessage{}
		}
		doc.Documents[name] = data
		return nil
	})
	if err != nil {
		return err
	}
	// A key goes to another host right after it was kept, so it must outlive a loss of power.
	return syncDir(d.v.Dir())
}

// update runs change on the document on the disk and writes it, unless change returns vault.ErrNoChange.
func (d *documents) update(change func(*document) error) error {
	if err := d.lock.failure(); err != nil {
		return err
	}
	_, err := d.v.Update(func(data []byte, _ []vault.Pending) ([]byte, []string, error) {
		var doc document
		// Without its document the vault would look like an empty station and get new keys.
		if data == nil || control.DecodeStrict(data, &doc) != nil {
			return nil, nil, vault.ErrDamaged
		}
		if err := change(&doc); err != nil {
			return nil, nil, err
		}
		out, err := encode(doc)
		return out, nil, err
	})
	// Only a missing document is fs.ErrNotExist to the package pairings, never a missing file of the vault.
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New(err.Error())
	}
	return err
}

func syncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return dir.Sync()
}
