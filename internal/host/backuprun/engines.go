package backuprun

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

const (
	// EnginesPath is the record of the rootless engines of the host in StagingDir, so every backup holds it: without the
	// range of its user, nobody can tell on another host which user of a container a file belongs to.
	EnginesPath = StagingDir + "/engines.json"
	// EnginesLast is the record of the last run, root only. An engine that cannot be asked keeps its entry from it.
	EnginesLast = StateDir + "/engines.json"
	// EnginesFormat is the format number of the record.
	EnginesFormat = 1
	// MaxEngines bounds the record.
	MaxEngines = 4 << 20
)

// Engine is a rootless engine as it was when the backup ran.
type Engine struct {
	// User is the owner of the engine and of its deploy service.
	User string `json:"user"`
	ownermap.Namespace
	// Volumes is the folder of its volumes, each in <name>/_data.
	Volumes string        `json:"volumes"`
	Stacks  []EngineStack `json:"stacks"`
}

// EngineStack is a stack of an engine and its folder.
type EngineStack struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
}

// Engines is the record. It never holds a secret.
type Engines struct {
	Format  int      `json:"format"`
	Engines []Engine `json:"engines"`
}

// engineUser is what the name of a user with a deploy service looks like.
var engineUser = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// ValidEngineUser reports whether name can be the owner of a rootless engine with a deploy service.
func ValidEngineUser(name string) bool { return engineUser.MatchString(name) }

// ParseEngines reads the record. It comes from a backup, so everything in it is checked: another format number, a
// damaged file and an entry no engine can have are refused.
func ParseEngines(data []byte) (Engines, error) {
	if err := formatnum.CheckJSON(EnginesPath, "format", data, EnginesFormat); err != nil {
		return Engines{}, err
	}
	var r Engines
	if err := json.Unmarshal(data, &r); err != nil {
		return Engines{}, &formatnum.DamagedError{File: EnginesPath}
	}
	for i, e := range r.Engines {
		n, err := ownermap.Check(e.Namespace)
		if err != nil || !ValidEngineUser(e.User) || !cleanAbs(e.Volumes) {
			return Engines{}, &formatnum.DamagedError{File: EnginesPath}
		}
		for _, s := range e.Stacks {
			if s.Name == "" || !cleanAbs(s.Dir) {
				return Engines{}, &formatnum.DamagedError{File: EnginesPath}
			}
		}
		r.Engines[i].Namespace = n
	}
	return r, nil
}

func cleanAbs(p string) bool { return filepath.IsAbs(p) && filepath.Clean(p) == p && p != "/" }

// ReadEngines reads the record at p; an empty one when there is none.
func ReadEngines(p string) (Engines, error) {
	data, ok, err := readForeign(p, MaxEngines)
	if err != nil || !ok {
		return Engines{}, err
	}
	return ParseEngines(data)
}

// WriteEngines writes the record to p, root only, through a new file. A folder that does not exist is not made: no
// backup is running then, or none is set up.
func WriteEngines(p string, r Engines) error {
	r.Format = EnginesFormat
	if r.Engines == nil {
		r.Engines = []Engine{}
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > MaxEngines {
		return fmt.Errorf("the record of the engines is larger than %d bytes", MaxEngines)
	}
	tmp := p + ".tmp"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
