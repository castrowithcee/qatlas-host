package stationperms

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

const (
	// CouplingsPath is the production path of the marks of the couplings, in the folder every deploy service reads. It is no
	// secret.
	CouplingsPath = "/etc/qhost-deploy/station-couplings.json"

	couplingSchema = 1
	// maxCouplings bounds the file.
	// shortcut: no id ever leaves the file, so it is full after about 15000 different ones; drop those without a station then.
	maxCouplings = 1 << 20
)

// ErrCouplings is a file of the couplings that nothing can rely on: no grant of a control station counts then.
var ErrCouplings = errors.New("the file of the couplings of the control stations is damaged or not in the hands of root alone, so no grant of a control station counts")

// couplings holds a random mark for each id of a control station. Every invitation and every removal gives the id a new one,
// also when the station comes back with the same key or by an undo, so what was given to it before is not given again. An
// id without one was coupled by an earlier release and not removed since. Base is the mark of every id without one after a
// damaged file was set aside, when nobody knows any more which ids had one.
type couplings struct {
	Schema    int               `json:"schema"`
	Base      string            `json:"base,omitempty"`
	Couplings map[string]string `json:"couplings"`
}

// Coupling returns the mark of the coupling of the control station in the file at path, which owner must own alone, its
// folder included; empty when the id has none or the file is missing. Read it after the key file, never before.
func Coupling(path string, owner uint32, station string) (string, error) {
	c, err := readCouplings(path, owner)
	if mark, ok := c.Couplings[station]; ok {
		return mark, err
	}
	return c.Base, err
}

// RenewCoupling gives the id a new mark. It makes the folder when it is missing, as on a host with rootless instances only. A
// file that cannot be used is kept, and the error is ErrCouplings or that of its format number.
func RenewCoupling(path string, owner uint32, station string) error {
	c, err := readCouplings(path, owner)
	if err != nil {
		return err
	}
	if c.Couplings == nil {
		c.Couplings = map[string]string{}
	}
	c.Couplings[station] = rand.Text()
	return writeCouplings(path, owner, c)
}

// RestartCouplings writes a new file in place of a missing one, which gives every id a new mark and so ends every grant of a
// control station.
func RestartCouplings(path string, owner uint32) error {
	return writeCouplings(path, owner, couplings{Base: rand.Text(), Couplings: map[string]string{}})
}

func writeCouplings(path string, owner uint32, c couplings) error {
	if err := makeFolder(filepath.Dir(path)); err != nil {
		return err
	}
	dir, err := OpenFolder(filepath.Dir(path), owner)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	c.Schema = couplingSchema
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if _, err := parseCouplings(path, data); err != nil {
		return fmt.Errorf("the new coupling is not written: %w", err)
	}
	return replace(dir, filepath.Base(path), data)
}

// makeFolder makes the folder at path, which every deploy service may read, unless there is one.
func makeFolder(path string) error {
	parent, err := nofollow.Open(filepath.Dir(path), "")
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	if _, err := parent.Lstat(filepath.Base(path)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir, err := parent.MkdirSub(filepath.Base(path), 0o755)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	f, err := dir.File()
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return f.Chmod(0o755) // whatever the umask took away
}

func readCouplings(path string, owner uint32) (couplings, error) {
	dir, err := OpenFolder(filepath.Dir(path), owner)
	if errors.Is(err, fs.ErrNotExist) {
		return couplings{}, nil
	}
	if err != nil {
		return couplings{}, fmt.Errorf("%w: %s", ErrCouplings, filepath.Dir(path))
	}
	defer func() { _ = dir.Close() }()
	data, err := readAlone(dir, path, owner, maxCouplings)
	if errors.Is(err, fs.ErrNotExist) {
		return couplings{}, nil
	}
	if err != nil {
		return couplings{}, fmt.Errorf("%w: %s", ErrCouplings, path)
	}
	return parseCouplings(path, data)
}

func parseCouplings(path string, data []byte) (couplings, error) {
	if len(data) > maxCouplings {
		return couplings{}, fmt.Errorf("%w: %s is too large", ErrCouplings, path)
	}
	if err := formatnum.CheckJSON(path, "schema", data, couplingSchema); formatnum.Is(err) {
		return couplings{}, err
	} else if err != nil {
		return couplings{}, fmt.Errorf("%w: %s", ErrCouplings, path)
	}
	var c couplings
	if !sameDocument(data, &c) {
		return couplings{}, fmt.Errorf("%w: %s", ErrCouplings, path)
	}
	for id, mark := range c.Couplings {
		if !namePattern.MatchString(id) || mark == "" {
			return couplings{}, fmt.Errorf("%w: %s", ErrCouplings, path)
		}
	}
	return c, nil
}

// sameDocument reads data into d and reports whether data is, but for white space, the very document this package writes
// for it: a repeated, unknown or otherwise spelled member, or anything after the end, would differ from what was decoded.
func sameDocument(data []byte, d any) bool {
	if json.Unmarshal(data, d) != nil {
		return false
	}
	var compact bytes.Buffer
	want, err := json.Marshal(d)
	return err == nil && json.Compact(&compact, data) == nil && bytes.Equal(compact.Bytes(), want)
}
