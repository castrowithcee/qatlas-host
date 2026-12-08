package backuptarget

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// FilePath is the list of the targets: root:qhost, 0640, readable by the administrators of the group qhost. It
	// does not exist before the first target.
	FilePath = "/etc/qhost/backup.json"
	// Format is the format number of the list.
	Format = 1
)

// State is the content of the list.
type State struct {
	Format  int               `json:"format"`
	Targets map[string]Target `json:"targets"`
}

// NewState is an empty list.
func NewState() State { return State{Format: Format, Targets: map[string]Target{}} }

// ParseState reads the list. An empty file counts as no list; another format number, an unknown field or a bad
// target is refused and the file is never read in part.
func ParseState(data []byte) (State, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return NewState(), nil
	}
	if err := formatnum.CheckJSON(FilePath, "format", data, Format); err != nil {
		return State{}, err
	}
	var s State
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return State{}, fmt.Errorf("%s cannot be read: %w", FilePath, err)
	}
	if s.Targets == nil {
		s.Targets = map[string]Target{}
	}
	for name, t := range s.Targets {
		if !ValidName(name) || t.Validate() != nil {
			return State{}, fmt.Errorf("%s holds a target that is not valid", FilePath)
		}
	}
	return s, nil
}

// Read reads the list at path; a missing file is an empty list.
func Read(path string) (State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewState(), nil
	}
	if err != nil {
		return State{}, err
	}
	return ParseState(data)
}

// Marshal writes the list in its stable form.
func (s State) Marshal() ([]byte, error) {
	s.Format = Format
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}

// With returns a copy of the list with the target set; nil removes it.
func (s State) With(name string, t *Target) State {
	out := State{Format: Format, Targets: maps.Clone(s.Targets)}
	if out.Targets == nil {
		out.Targets = map[string]Target{}
	}
	if t == nil {
		delete(out.Targets, name)
	} else {
		out.Targets[name] = *t
	}
	return out
}
