package pairings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
	// fileSchema is the format number of control-pairings.json. Format 1 names no key: every pairing holds the one
	// key of format 1 of the key file. Formats 1 and 2 hold no group.
	fileSchema = 3
)

// Pairing is one host this instance is coupled to. It names the host and the key it presented, and holds no
// secret: the single-use key and the token are gone once the pairing stands. KeyFingerprint is the SHA256
// fingerprint of the key of this instance the host holds; TryingKeyFingerprint, when set, is a key sent in a swap
// whose outcome is not known, so the host holds one of the two. Group is a name for sorting the hosts and carries
// no right; it never leaves this instance.
type Pairing struct {
	Address              string    `json:"address"`
	Port                 int       `json:"port"`
	HostKeyType          string    `json:"host_key_type"`
	HostKeyFingerprint   string    `json:"host_key_fingerprint"`
	ID                   string    `json:"id"`
	Role                 string    `json:"role"`
	PairedAt             time.Time `json:"paired_at"`
	KeyFingerprint       string    `json:"key_fingerprint,omitempty"`
	TryingKeyFingerprint string    `json:"trying_key_fingerprint,omitempty"`
	Group                string    `json:"group,omitempty"`
}

// samePairing reports whether a and b are the same pairing, so a host paired again in between is not touched.
func samePairing(a, b Pairing) bool {
	return a.Address == b.Address && a.Port == b.Port && a.HostKeyFingerprint == b.HostKeyFingerprint && a.ID == b.ID
}

type doc struct {
	Schema   int       `json:"schema"`
	Pairings []Pairing `json:"pairings"`
}

// Store is the list of pairings. No file means none; nothing is written before the first pairing, and a file of
// format 1 is written in the current format only by a change.
type Store struct {
	store    *configfile.Store[doc]
	stateDir string
}

// Open prepares the list in stateDir.
func Open(stateDir string) (*Store, error) {
	path := filepath.Join(stateDir, File)
	st, err := configfile.NewStore(path, configfile.Codec[doc]{
		Validate: func(d doc) error { return validate(path, d) },
		Encode:   func(d doc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (doc, error) {
			var d doc
			if err := formatnum.CheckJSON(path, "schema", b, fileSchema, 1, 2); err != nil {
				return d, err
			}
			return d, strictDecode(b, &d)
		},
	})
	if err != nil {
		return nil, err
	}
	return &Store{store: st, stateDir: stateDir}, nil
}

// validate checks the number and that a pairing names its key and its group only as its format allows.
func validate(path string, d doc) error {
	if err := formatnum.Check(path, "schema", d.Schema, fileSchema, 1, 2); err != nil {
		return err
	}
	for _, p := range d.Pairings {
		if (p.KeyFingerprint == "") != (d.Schema == 1) || (d.Schema == 1 && p.TryingKeyFingerprint != "") {
			return fmt.Errorf("%s is damaged: a pairing does not name its key as format %d does", path, d.Schema)
		}
		if p.Group != "" && d.Schema < 3 {
			return fmt.Errorf("%s is damaged: a pairing holds a group, which format %d does not", path, d.Schema)
		}
	}
	return nil
}

// upgrade returns d in the current format. Format 2 only gets the number. Every pairing of format 1 holds the
// current key: the pairings are written in the current format before the key file ever holds a second key.
func (s *Store) upgrade(d doc) (doc, error) {
	if d.Schema == fileSchema {
		return d, nil
	}
	from := d.Schema
	d.Schema, d.Pairings = fileSchema, slices.Clone(d.Pairings)
	if len(d.Pairings) == 0 || from > 1 {
		return d, nil
	}
	keys, err := LoadKeys(s.stateDir)
	if err != nil {
		return d, err
	}
	for i := range d.Pairings {
		d.Pairings[i].KeyFingerprint = Fingerprint(keys.Current)
	}
	return d, nil
}

// List returns the pairings in the order they were made. Without a key file, a pairing of format 1 names no key.
func (s *Store) List() ([]Pairing, error) {
	d, _, err := s.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	up, err := s.upgrade(d)
	if errors.Is(err, fs.ErrNotExist) {
		return d.Pairings, nil
	}
	return up.Pairings, err
}

// Add keeps p, holding the current key when p names none. A pairing with the same address and port, or the same
// host key, is the same host and is replaced.
func (s *Store) Add(p Pairing) error {
	_, err := s.store.Update(func(d doc) (doc, error) {
		d, err := s.upgrade(d)
		if err != nil {
			return d, err
		}
		if p.KeyFingerprint == "" {
			keys, err := LoadKeys(s.stateDir)
			if err != nil {
				return d, err
			}
			p.KeyFingerprint = Fingerprint(keys.Current)
		}
		list := slices.DeleteFunc(d.Pairings, func(o Pairing) bool {
			same := o.HostKeyFingerprint == p.HostKeyFingerprint || (o.Address == p.Address && o.Port == p.Port)
			if same && p.Group == "" {
				p.Group = o.Group // a host paired again keeps its group
			}
			return same
		})
		return doc{Schema: fileSchema, Pairings: append(list, p)}, nil
	})
	return err
}

// SetKey records that the host of p holds key and, when trying is not empty, may hold trying instead.
func (s *Store) SetKey(p Pairing, key, trying string) error {
	_, err := s.store.Update(func(d doc) (doc, error) {
		d, err := s.upgrade(d)
		for i, o := range d.Pairings {
			if samePairing(o, p) {
				d.Pairings[i].KeyFingerprint, d.Pairings[i].TryingKeyFingerprint = key, trying
			}
		}
		return d, err
	})
	return err
}

// upgradeFile writes a file of an older format in the current format and leaves any other as it is.
func (s *Store) upgradeFile() error {
	d, _, err := s.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) || (err == nil && d.Schema == fileSchema) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.store.Update(s.upgrade)
	return err
}

// CheckFormat checks the format numbers of all files in stateDir, changing nothing. A file that does not exist
// passes.
func CheckFormat(stateDir string) []error {
	var errs []error
	for _, f := range []struct {
		name   string
		schema int
		older  []int
	}{{File, fileSchema, []int{1, 2}}, {KeyFile, keySchema, []int{1}}} {
		if err := formatnum.CheckFile(filepath.Join(stateDir, f.name), "schema", f.schema, f.older...); err != nil {
			errs = append(errs, err)
		}
	}
	if err := formatnum.CheckFile(filepath.Join(stateDir, EscrowKeyFile), "schema", escrowKeySchema); err != nil {
		errs = append(errs, err)
	}
	return errs
}

func strictDecode(b []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}
