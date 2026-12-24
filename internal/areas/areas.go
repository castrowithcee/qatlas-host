// Package areas stores which purpose areas of qhost are shown on the host. An area is a part of the product that
// only some hosts need: deploy and control. The choice is a display choice: it starts and stops no
// service and removes nothing. It lives in one file in the configuration folder of the host service, read by the
// host service and by the administrators in its group, written only by the client running under sudo.
package areas

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

const (
	// FilePath is the production path of the file; the folder belongs to root and the group qhost, mode 0750.
	FilePath = "/etc/qhost/areas.json"
	// Deploy is the area of the deploy service: stacks, runs, containers and the settings of the instances.
	Deploy = "deploy"
	// Control is the area of the control station: the hosts this instance is coupled to, with their state. It is
	// never detected: it is on only after an explicit choice.
	Control = "control"

	fileSchema = 1
	fileMode   = 0o644
)

// Known lists the areas this version offers, in the order they are shown.
var Known = []string{Deploy, Control}

// ErrFile is a file that cannot be used: its content is malformed. A format number this version does not read
// is refused with the error of the formatnum package. The file is never changed because of either.
var ErrFile = errors.New("the purpose areas file cannot be used")

type doc struct {
	Schema int             `json:"schema"`
	Areas  map[string]bool `json:"areas"`
}

// IsKnown reports whether name is an area of this version.
func IsKnown(name string) bool { return slices.Contains(Known, name) }

// Read returns the choices stored in the file at path; a missing file is no error and gives no choices, which is
// the normal state of a host that never made one. Areas of a newer version are returned too.
func Read(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parse(path, data)
}

func parse(path string, data []byte) (map[string]bool, error) {
	if err := formatnum.CheckJSON(path, "schema", data, fileSchema); err != nil {
		return nil, err
	}
	var d doc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || d.Areas == nil {
		return nil, fmt.Errorf("%w: %s is malformed", ErrFile, path)
	}
	return d.Areas, nil
}

// Enabled tells whether the area is shown. Without a stored choice it is shown when present reports that the
// host has what the area is about (for deploy: a set up deploy service or instance). chosen is true when the
// file holds the choice.
func Enabled(path, area string, present func() bool) (on, chosen bool, err error) {
	choices, err := Read(path)
	if err != nil {
		return false, false, err
	}
	if on, ok := choices[area]; ok {
		return on, true, nil
	}
	return present(), false, nil
}

// Write stores the choice for area in the file at path and keeps the choices for other areas. Only root may
// call it: the caller checks that. The folder must be a plain folder of the writing user that no one else can
// write, and a link is never followed. A file that exists but cannot be used is refused and kept. The file is
// written whole to a temporary file and moved over.
func Write(path, area string, on bool) error {
	if !IsKnown(area) {
		return fmt.Errorf("unknown purpose area %q", area)
	}
	dir, err := nofollow.Open(filepath.Dir(path), "")
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := checkDir(dir, filepath.Dir(path)); err != nil {
		return err
	}
	name := filepath.Base(path)
	choices, err := readIn(dir, path, name)
	if err != nil {
		return err
	}
	data, err := Content(choices, area, on)
	if err != nil {
		return err
	}
	tmp, err := dir.CreateTemp(".areas-*", fileMode)
	if err != nil {
		return err
	}
	defer dir.Remove(filepath.Base(tmp.Name()))
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(fileMode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return dir.Rename(filepath.Base(tmp.Name()), name)
}

// Content is what Write makes of the file with these choices when it stores the one for area.
func Content(choices map[string]bool, area string, on bool) ([]byte, error) {
	next := map[string]bool{area: on}
	for name, was := range choices {
		if name != area {
			next[name] = was
		}
	}
	data, err := json.MarshalIndent(doc{Schema: fileSchema, Areas: next}, "", "  ")
	return append(data, '\n'), err
}

// readIn reads the file name in dir without following a link; a link in its place is an error.
func readIn(dir *nofollow.Dir, path, name string) (map[string]bool, error) {
	f, err := dir.OpenFile(name, unix.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return parse(path, data)
}

// checkDir refuses a folder that another user than the writer owns or that group or others can write.
func checkDir(dir *nofollow.Dir, path string) error {
	var st unix.Stat_t
	if err := unix.Stat(dir.Path(), &st); err != nil {
		return err
	}
	if int(st.Uid) != os.Geteuid() || st.Mode&0o022 != 0 {
		return fmt.Errorf("%s must be a folder of root that only root can write; nothing was written", path)
	}
	return nil
}
