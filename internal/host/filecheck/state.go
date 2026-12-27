package filecheck

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/filelock"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

const (
	knownFormat = 1
	openFormat  = 1
	// maxKnown bounds the unpacked file, which names every file of every package.
	maxKnown = 512 << 20
)

// known is what the host was like when the stored state was taken: it tells the next run what an update explains.
type known struct {
	Format int `json:"format"`
	// Config is the configuration AIDE ran with and Program the version of qhost.
	Config  string `json:"config"`
	Program string `json:"program"`
	// Packages are the packages with their versions, of which the first Installed were installed. The rest are those of open
	// changes, whose stored state is older.
	Packages  []string       `json:"packages"`
	Installed int            `json:"installed"`
	Files     map[string]int `json:"files"`
	// Accounts are the lines of the account files, see accounts.go.
	Accounts map[string]map[string]string `json:"accounts"`
}

// packageOf is the package that the file belonged to in the stored state, or "".
func (k *known) packageOf(path string) string {
	if i, ok := k.Files[path]; ok && i >= 0 && i < len(k.Packages) {
		return k.Packages[i]
	}
	return ""
}

// newKnown describes the host after a run. For each open change it keeps what was known before.
func newKnown(before *known, in pkgmgr.Inventory, config, program string, open map[string]*change) *known {
	k := &known{Format: knownFormat, Config: config, Program: program, Files: make(map[string]int, len(in.Files))}
	index := map[string]int{}
	add := func(pkg string) int {
		i, ok := index[pkg]
		if !ok {
			i = len(k.Packages)
			index[pkg], k.Packages = i, append(k.Packages, pkg)
		}
		return i
	}
	for _, pkg := range slices.Sorted(maps.Keys(in.Times)) {
		add(pkg)
	}
	k.Installed = len(k.Packages)
	for path, f := range in.Files {
		k.Files[path] = add(f.Package)
	}
	for _, c := range open {
		if pkg := before.packageOf(c.path); pkg != "" {
			k.Files[c.path] = add(pkg)
		} else {
			delete(k.Files, c.path)
		}
	}
	return k
}

func (s store) readKnown() (*known, error) {
	path := s.file(recipes.AideKnownFile)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, &formatnum.DamagedError{File: path}
	}
	data, err := io.ReadAll(io.LimitReader(z, maxKnown))
	if err != nil {
		return nil, &formatnum.DamagedError{File: path}
	}
	if err := formatnum.CheckJSON(path, "format", data, knownFormat); err != nil {
		return nil, err
	}
	var k known
	if json.Unmarshal(data, &k) != nil || k.Installed < 0 || k.Installed > len(k.Packages) {
		return nil, &formatnum.DamagedError{File: path}
	}
	return &k, nil
}

func (s store) writeKnown(k *known) error {
	to := s.file(recipes.AideKnownFile)
	f, err := os.OpenFile(to+tmpSuffix, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	return finishFile(f, to, errors.Join(json.NewEncoder(z).Encode(k), z.Close()))
}

// openState are the open changes with the numbers people name them by. A number belongs to one file with one content and is
// never used again, and so does the number of a group.
type openState struct {
	Format int `json:"format"`
	// Baseline is when the stored state was made anew, Run when the last run that got through began.
	Baseline time.Time `json:"baseline"`
	Run      time.Time `json:"run"`
	// Last is the last number given away.
	Last int64 `json:"last"`
	// Files are at most maxOpen open changes; Rest counts those above, which get a number when others are accepted.
	Files  []openFile  `json:"files"`
	Rest   int         `json:"rest"`
	Groups []openGroup `json:"groups"`
	// Report is what the last run said about itself.
	Report Report `json:"report"`
}

type openFile struct {
	ID int64 `json:"id"`
	// Key is the path as the databases have it.
	Key  string `json:"key"`
	Kind Kind   `json:"kind"`
	// Seen names the content: the checksum of the record of the new database, for a deleted file that of the stored one.
	Seen  string    `json:"seen"`
	Since time.Time `json:"since"`
}

func (s store) readOpen() (*openState, error) {
	path := s.file(recipes.AideOpenFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if err := formatnum.CheckJSON(path, "format", data, openFormat); err != nil {
		return nil, err
	}
	var o openState
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&o) != nil {
		return nil, &formatnum.DamagedError{File: path}
	}
	return &o, nil
}

func (s store) writeOpen(o *openState) error {
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return s.write(recipes.AideOpenFile, append(data, '\n'))
}

func (s store) write(name string, data []byte) error {
	f, err := os.OpenFile(s.file(name)+tmpSuffix, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return finishFile(f, s.file(name), err)
}

// lock keeps a run and the acceptance of a change apart while they write. It does not wait for the hours of a run: a run
// takes it only at its end.
func (s store) lock() (func(), error) {
	f, err := os.OpenFile(s.file(recipes.AideLockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock the stored state: %w", err)
	}
	if err := filelock.Lock(f); err != nil {
		f.Close()
		return nil, err
	}
	return func() { _ = filelock.Unlock(f); f.Close() }, nil
}
