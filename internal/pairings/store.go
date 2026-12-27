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

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// File holds, in the state folder of the host service, the hosts this instance is coupled to.
	File = "control-pairings.json"
	// fileSchema is the format number of control-pairings.json. Format 1 names no key: every pairing holds the one
	// key of format 1 of the key file. Formats 1 and 2 hold no group, before format 4 every pairing is direct, and before
	// format 5 none waits for its admission.
	fileSchema = 5
)

// Pairing is one host this instance is coupled to. It names the host and the key it presented, and holds no
// secret: the single-use key and the token are gone once the pairing stands. KeyFingerprint is the SHA256
// fingerprint of the key of this instance the host holds; TryingKeyFingerprint, when set, is a key sent in a swap
// whose outcome is not known, so the host holds one of the two. Group is a name for sorting the hosts and carries
// no right; it never leaves this instance. Relay, when set, is a way over qrelay; only then Address and Port may be
// missing. Admission, when set, says that the host has not accepted a login of this instance yet: the pairing came from
// another control station, and Admission is the state of control.ValidDeviceState that station last read from the host.
type Pairing struct {
	Address              string    `json:"address,omitempty"`
	Port                 int       `json:"port,omitempty"`
	Relay                *Relay    `json:"relay,omitempty"`
	HostKeyType          string    `json:"host_key_type"`
	HostKeyFingerprint   string    `json:"host_key_fingerprint"`
	ID                   string    `json:"id"`
	Role                 string    `json:"role"`
	PairedAt             time.Time `json:"paired_at"`
	KeyFingerprint       string    `json:"key_fingerprint,omitempty"`
	TryingKeyFingerprint string    `json:"trying_key_fingerprint,omitempty"`
	Group                string    `json:"group,omitempty"`
	Admission            string    `json:"admission,omitempty"`
}

// samePairing reports whether a and b are the same pairing, so a host paired again in between is not touched.
func samePairing(a, b Pairing) bool {
	return a.Address == b.Address && a.Port == b.Port && a.HostKeyFingerprint == b.HostKeyFingerprint && a.ID == b.ID
}

type doc struct {
	Schema   int       `json:"schema"`
	Pairings []Pairing `json:"pairings"`
}

// Store is the list of pairings. No document means none; nothing is written before the first pairing, and a document of
// format 1 is written in the current format only by a change.
type Store struct{ files Storage }

// Open returns the list in files.
func Open(files Storage) *Store { return &Store{files: files} }

var pairingsForm = form[doc]{
	name: File,
	decode: func(where string, b []byte) (doc, error) {
		var d doc
		if err := formatnum.CheckJSON(where, "schema", b, fileSchema, 1, 2, 3, 4); err != nil {
			return d, err
		}
		return d, strictDecode(b, &d)
	},
	validate: validate,
}

// validate checks the number and that a pairing names its key, its group and its ways only as its format allows.
func validate(path string, d doc) error {
	if err := formatnum.Check(path, "schema", d.Schema, fileSchema, 1, 2, 3, 4); err != nil {
		return err
	}
	for _, p := range d.Pairings {
		if (p.KeyFingerprint == "") != (d.Schema == 1) || (d.Schema == 1 && p.TryingKeyFingerprint != "") {
			return fmt.Errorf("%s is damaged: a pairing does not name its key as format %d does", path, d.Schema)
		}
		if p.Group != "" && d.Schema < 3 {
			return fmt.Errorf("%s is damaged: a pairing holds a group, which format %d does not", path, d.Schema)
		}
		if p.Relay != nil && d.Schema < 4 {
			return fmt.Errorf("%s is damaged: a pairing holds a way over qrelay, which format %d does not", path, d.Schema)
		}
		if p.Admission != "" && d.Schema < 5 {
			return fmt.Errorf("%s is damaged: a pairing waits for its admission, which format %d does not know", path, d.Schema)
		}
		if err := p.CheckRoute(); err != nil && d.Schema >= 4 {
			return fmt.Errorf("%s is damaged: %w", path, err)
		}
	}
	return nil
}

// currentKey returns the fingerprint of the current key of this instance.
type currentKey func() (string, error)

func (s *Store) currentKey() (string, error) {
	keys, err := LoadKeys(s.files)
	if err != nil {
		return "", err
	}
	return Fingerprint(keys.Current), nil
}

// upgrade returns d in the current format. Formats 2 to 4 only get the number. Every pairing of format 1 holds the
// current key: the pairings are written in the current format before the key document ever holds a second key.
func upgrade(d doc, current currentKey) (doc, error) {
	if d.Schema == fileSchema {
		return d, nil
	}
	from := d.Schema
	d.Schema, d.Pairings = fileSchema, slices.Clone(d.Pairings)
	if len(d.Pairings) == 0 || from > 1 {
		return d, nil
	}
	fp, err := current()
	if err != nil {
		return d, err
	}
	for i := range d.Pairings {
		d.Pairings[i].KeyFingerprint = fp
	}
	return d, nil
}

// change replaces the list, in the current format, by what edit returns. The key is read before, since a change of one
// document must not read another.
func (s *Store) change(edit func(doc, currentKey) (doc, error)) error {
	fp, keyErr := s.currentKey()
	current := func() (string, error) { return fp, keyErr }
	return pairingsForm.change(s.files, func(d doc) (doc, error) {
		d, err := upgrade(d, current)
		if err != nil {
			return d, err
		}
		return edit(d, current)
	})
}

// List returns the pairings in the order they were made. Without a key, a pairing of format 1 names none.
func (s *Store) List() ([]Pairing, error) {
	d, err := pairingsForm.load(s.files)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	up, err := upgrade(d, s.currentKey)
	if errors.Is(err, fs.ErrNotExist) {
		return d.Pairings, nil
	}
	return up.Pairings, err
}

// Add keeps p, holding the current key when p names none. A pairing with the same host key, or one reached the same way,
// is the same host and is replaced. A host with the same host key keeps its way over qrelay when p names none.
func (s *Store) Add(p Pairing) error {
	return s.change(func(d doc, current currentKey) (doc, error) {
		if p.KeyFingerprint == "" {
			fp, err := current()
			if err != nil {
				return d, err
			}
			p.KeyFingerprint = fp
		}
		list := slices.DeleteFunc(d.Pairings, func(o Pairing) bool {
			same := o.HostKeyFingerprint == p.HostKeyFingerprint || sameRoute(o, p)
			if o.HostKeyFingerprint == p.HostKeyFingerprint && p.Relay == nil {
				p.Relay = o.Relay
			}
			if same && p.Group == "" {
				p.Group = o.Group // a host paired again keeps its group
			}
			return same
		})
		return doc{Schema: fileSchema, Pairings: append(list, p)}, nil
	})
}

// SetKey records that the host of p holds key and, when trying is not empty, may hold trying instead.
func (s *Store) SetKey(p Pairing, key, trying string) error {
	return s.change(func(d doc, _ currentKey) (doc, error) {
		for i, o := range d.Pairings {
			if samePairing(o, p) {
				d.Pairings[i].KeyFingerprint, d.Pairings[i].TryingKeyFingerprint = key, trying
			}
		}
		return d, nil
	})
}

// upgradeFile writes a document of an older format in the current format and leaves any other as it is.
func (s *Store) upgradeFile() error {
	d, err := pairingsForm.load(s.files)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && d.Schema == fileSchema) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.change(func(d doc, _ currentKey) (doc, error) { return d, nil })
}

// CheckFormat checks the format numbers of all files in stateDir, changing nothing. A file that does not exist
// passes.
func CheckFormat(stateDir string) []error {
	var errs []error
	for _, f := range []struct {
		name   string
		schema int
		older  []int
	}{{File, fileSchema, []int{1, 2, 3, 4}}, {KeyFile, keySchema, []int{1}}, {EscrowKeyFile, escrowKeySchema, nil}, {BackupKeysFile, backupKeysSchema, nil}, {MovesFile, movesSchema, nil}} {
		if err := formatnum.CheckFile(filepath.Join(stateDir, f.name), "schema", f.schema, f.older...); err != nil {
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
