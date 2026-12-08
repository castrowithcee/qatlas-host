package pairings

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// File holds, in the state folder of the host service, the hosts this instance is coupled to.
	File = "control-pairings.json"
	// fileSchema is the format number of control-pairings.json.
	fileSchema = 1
)

// Pairing is one host this instance is coupled to. It names the host and the key it presented, and holds no
// secret: the single-use key and the token are gone once the pairing stands.
type Pairing struct {
	Address            string    `json:"address"`
	Port               int       `json:"port"`
	HostKeyType        string    `json:"host_key_type"`
	HostKeyFingerprint string    `json:"host_key_fingerprint"`
	ID                 string    `json:"id"`
	Role               string    `json:"role"`
	PairedAt           time.Time `json:"paired_at"`
}

type doc struct {
	Schema   int       `json:"schema"`
	Pairings []Pairing `json:"pairings"`
}

// Store is the list of pairings. No file means none; nothing is written before the first pairing.
type Store struct {
	store *configfile.Store[doc]
}

// Open prepares the list in stateDir.
func Open(stateDir string) (*Store, error) {
	path := filepath.Join(stateDir, File)
	st, err := configfile.NewStore(path, configfile.Codec[doc]{
		Validate: func(d doc) error { return formatnum.Check(path, "schema", d.Schema, fileSchema) },
		Encode:   func(d doc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (doc, error) {
			var d doc
			if err := formatnum.CheckJSON(path, "schema", b, fileSchema); err != nil {
				return d, err
			}
			return d, strictDecode(b, &d)
		},
	})
	if err != nil {
		return nil, err
	}
	return &Store{store: st}, nil
}

// List returns the pairings in the order they were made.
func (s *Store) List() ([]Pairing, error) {
	d, _, err := s.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return d.Pairings, err
}

// Add keeps p. A pairing with the same address and port, or the same host key, is the same host and is replaced.
func (s *Store) Add(p Pairing) error {
	_, err := s.store.Update(func(d doc) (doc, error) {
		list := slices.DeleteFunc(slices.Clone(d.Pairings), func(o Pairing) bool {
			return o.HostKeyFingerprint == p.HostKeyFingerprint || (o.Address == p.Address && o.Port == p.Port)
		})
		return doc{Schema: fileSchema, Pairings: append(list, p)}, nil
	})
	return err
}

// CheckFormat checks the format numbers of both files in stateDir, changing nothing. A file that does not exist
// passes.
func CheckFormat(stateDir string) []error {
	var errs []error
	for _, f := range []struct {
		name   string
		schema int
	}{{File, fileSchema}, {KeyFile, keySchema}} {
		if err := formatnum.CheckFile(filepath.Join(stateDir, f.name), "schema", f.schema); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func strictDecode(b []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}
