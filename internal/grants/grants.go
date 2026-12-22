// Package grants keeps the standing grants of one deploy instance in a single private file below its state
// directory, replaced atomically. It decides when a stored grant is valid and knows nothing of what a grant
// allows at run time. A file it cannot read is never written: every grant then counts as invalid.
package grants

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	fileName = "grants.json"
	// fileSchema is the format number of the grants file.
	fileSchema = 2
	// userSchema is the format number of an earlier release, whose grants are those of users only.
	userSchema = 1
)

var (
	// ErrNotFound answers the removal of an ID no grant has.
	ErrNotFound = errors.New("no such grant")
	// ErrFull answers the addition of a grant to a file that holds control.GrantMax already.
	ErrFull = errors.New("the instance has the most grants it may have")
)

type document struct {
	Schema int             `json:"schema"`
	Grants []control.Grant `json:"grants"`
}

// Store is the file of the grants of one instance.
type Store struct {
	store *configfile.Store[document]
}

// Open prepares the file below stateDir; nothing is read or written yet.
func Open(stateDir string) (*Store, error) {
	path := filepath.Join(stateDir, fileName)
	st, err := configfile.NewStore(path, configfile.Codec[document]{
		Validate: func(d document) error {
			if err := formatnum.Check(path, "schema", d.Schema, fileSchema, userSchema); err != nil {
				return err
			}
			if d.Schema == userSchema && slices.ContainsFunc(d.Grants, ofStation) {
				return errors.New("a grant of a control station in a file of the format for users")
			}
			return validate(d.Grants)
		},
		Encode: func(d document) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (document, error) {
			var d document
			if err := formatnum.CheckJSON(path, "schema", b, fileSchema, userSchema); err != nil {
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

// CheckFormat checks the format number of the grants file in stateDir without changing it.
func CheckFormat(stateDir string) error {
	return formatnum.CheckFile(filepath.Join(stateDir, fileName), "schema", fileSchema, userSchema)
}

// ofStation reports whether g carries anything of a grant of a control station.
func ofStation(g control.Grant) bool {
	return g.Station != "" || g.Key != "" || g.Coupling != "" || g.AllStacks
}

// Same reports whether two grants are for the same holder, action and stack, so that only one of them is stored. The key of
// a control station does not make another grant.
func Same(a, b control.Grant) bool {
	return a.UID == b.UID && a.Station == b.Station && a.AllStacks == b.AllStacks && a.Action == b.Action && a.Stack == b.Stack
}

var keyPattern = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// ValidKey reports whether key has the form of the SHA256 fingerprint of a key.
func ValidKey(key string) bool { return keyPattern.MatchString(key) }

// shaped reports whether g is a grant of one user or of one control station, never of both or of neither, for one action on
// one stack or, for a control station, on all of them.
func shaped(g control.Grant) bool {
	if ofStation(g) && (g.User != "" || g.UID != 0 || !control.ValidStationID(g.Station) || !ValidKey(g.Key)) || !ofStation(g) && g.User == "" {
		return false
	}
	if g.AllStacks {
		return g.Action == "" && g.Stack == ""
	}
	return slices.Contains(control.GrantActions, g.Action) && g.Stack != ""
}

// validate checks the shape of every grant: the form of its parts and the uniqueness of its ID and, by Same, of what it
// is for. What the parts mean is the business of the caller.
func validate(list []control.Grant) error {
	if len(list) > control.GrantMax {
		return errors.New("too many grants")
	}
	ids := map[string]bool{}
	for i, g := range list {
		if !control.ValidGrantID(g.ID) || ids[g.ID] {
			return errors.New("invalid or repeated grant ID")
		}
		ids[g.ID] = true
		if slices.ContainsFunc(list[:i], func(x control.Grant) bool { return Same(x, g) }) {
			return errors.New("grant stored twice")
		}
		if !shaped(g) {
			return errors.New("invalid grant")
		}
		if g.Expires != "" {
			if _, err := ParseExpires(g.Expires); err != nil {
				return errors.New("invalid expiry")
			}
		}
	}
	return nil
}

// ParseExpires reads an expiry date of the form control.GrantExpiresLayout and returns its start in UTC.
func ParseExpires(s string) (time.Time, error) {
	return time.ParseInLocation(control.GrantExpiresLayout, s, time.UTC)
}

// List returns the grants in the order they were added. A missing file holds none. Any other failure, a file
// that is damaged or of an unknown format number included, is the error; the file stays as it is.
func (s *Store) List() ([]control.Grant, error) {
	d, _, err := s.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return d.Grants, nil
}

// Upsert stores g. A grant that is the same by Same keeps its ID and its origin and takes the user name, the key and the
// coupling of the control station and the expiry of g, and replaced is true. A new grant gets a new ID.
func (s *Store) Upsert(g control.Grant) (stored control.Grant, replaced bool, err error) {
	_, err = s.store.Update(func(d document) (document, error) {
		d.Schema = fileSchema
		for i, x := range d.Grants {
			if Same(x, g) {
				d.Grants[i].User, d.Grants[i].Key, d.Grants[i].Coupling, d.Grants[i].Expires = g.User, g.Key, g.Coupling, g.Expires
				stored, replaced = d.Grants[i], true
				return d, nil
			}
		}
		if len(d.Grants) >= control.GrantMax {
			return d, ErrFull
		}
		id, err := newID(d.Grants)
		if err != nil {
			return d, err
		}
		g.ID = id
		d.Grants = append(d.Grants, g)
		stored = g
		return d, nil
	})
	if err != nil {
		return control.Grant{}, false, err
	}
	return stored, replaced, nil
}

// Remove deletes the grant with the ID and returns it; ErrNotFound when there is none.
func (s *Store) Remove(id string) (control.Grant, error) {
	var gone control.Grant
	_, err := s.store.Update(func(d document) (document, error) {
		i := slices.IndexFunc(d.Grants, func(x control.Grant) bool { return x.ID == id })
		if i < 0 {
			return d, ErrNotFound
		}
		d.Schema = fileSchema
		gone = d.Grants[i]
		d.Grants = slices.Delete(d.Grants, i, i+1)
		return d, nil
	})
	return gone, err
}

func newID(taken []control.Grant) (string, error) {
	for range 8 {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		id := control.GrantIDPrefix + hex.EncodeToString(b[:])
		if !slices.ContainsFunc(taken, func(x control.Grant) bool { return x.ID == id }) {
			return id, nil
		}
	}
	return "", errors.New("no free grant ID")
}

// Known is what the instance and the host know today of what a grant names.
type Known struct {
	// Stack tells whether the instance has the stack.
	Stack func(string) bool
	// User returns the name the user ID has and false for nobody.
	User func(uint32) (string, bool)
	// Station returns the SHA256 fingerprint of the key the host holds of a control station of the role propose, empty for
	// none, and the mark of its coupling.
	Station func(id string) (key, coupling string)
}

// Invalid returns why g does not hold at now, one of the control.Grant reasons, or "" for a valid grant. The
// first reason that applies is named: expired, then stack missing, then that of its holder.
func Invalid(g control.Grant, now time.Time, known Known) string {
	if g.Expires != "" {
		day, err := ParseExpires(g.Expires)
		if err != nil || !now.UTC().Before(day.AddDate(0, 0, 1)) {
			return control.GrantExpired
		}
	}
	if !g.AllStacks && !known.Stack(g.Stack) {
		return control.GrantStackMissing
	}
	if g.Station == "" {
		if name, ok := known.User(g.UID); !ok || name != g.User {
			return control.GrantUserChanged
		}
		return ""
	}
	switch key, coupling := known.Station(g.Station); {
	case key == "" || key == g.Key && coupling != g.Coupling:
		return control.GrantNotCoupled
	case key != g.Key:
		return control.GrantKeyChanged
	}
	return ""
}
