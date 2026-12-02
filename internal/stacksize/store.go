package stacksize

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	fileName = "sizes.json"
	// fileSchema is the format number of the sizes file.
	fileSchema = 1
)

type document struct {
	Schema int                          `json:"schema"`
	Stacks map[string]control.StackSize `json:"stacks"`
}

// Store keeps the last measurement of each stack in one file below the state directory, replaced atomically. A
// file it cannot read, one with an unknown format number included, is never written.
type Store struct {
	store *configfile.Store[document]
}

// OpenStore prepares the file below stateDir; nothing is read or written yet.
func OpenStore(stateDir string) (*Store, error) {
	path := filepath.Join(stateDir, fileName)
	st, err := configfile.NewStore(path, configfile.Codec[document]{
		Validate: func(d document) error { return formatnum.Check(path, "schema", d.Schema, fileSchema) },
		Encode:   func(d document) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (document, error) {
			var d document
			if err := formatnum.CheckJSON(path, "schema", b, fileSchema); err != nil {
				return d, err
			}
			dec := json.NewDecoder(bytes.NewReader(b))
			dec.DisallowUnknownFields()
			return d, dec.Decode(&d)
		},
	})
	if err != nil {
		return nil, err
	}
	return &Store{store: st}, nil
}

// All returns the stored measurements by stack name; a missing file holds none.
func (s *Store) All() (map[string]control.StackSize, error) {
	d, _, err := s.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return d.Stacks, err
}

// Put stores the measurement of its stack and drops those of stacks not in keep, so the file does not collect
// stacks that are gone. keep is ignored when nil.
func (s *Store) Put(m control.StackSize, keep []string) error {
	_, err := s.store.Update(func(d document) (document, error) {
		d.Schema = fileSchema
		if d.Stacks == nil {
			d.Stacks = map[string]control.StackSize{}
		}
		d.Stacks[m.Stack] = m
		if keep != nil {
			for name := range d.Stacks {
				if !slices.Contains(keep, name) {
					delete(d.Stacks, name)
				}
			}
		}
		return d, nil
	})
	return err
}
