package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// StatePath is the state file of the recipes: root:qhost, 0640. It does not exist before the first recipe.
	StatePath = "/etc/qhost/recipes.json"
	// StateFormat is the format number of the state file. Format 1 has neither Files nor a revision in its entries and is
	// read as it is. A file is written in format 2 while no entry has Unscheduled, so that a release before it reads it.
	StateFormat = 3
	plainFormat = 2
)

// Origin says how qhost came to lead a tool.
type Origin string

const (
	OriginInstalled Origin = "installed"
	OriginTakenOver Origin = "taken-over"
)

// Entry is what qhost remembers about one recipe it leads. Secret settings are not part of it; they live in
// the vault under SecretName.
type Entry struct {
	Origin  Origin `json:"origin"`
	Version string `json:"version,omitempty"`
	// Packages are the packages qhost itself installed for the recipe. Remove and undo touch no other
	// package: one that was there before, such as a library shared with other tools, is not qhost's to remove.
	// A taken-over recipe has none, so removing it only ends qhost's lead.
	Packages []string          `json:"packages,omitempty"`
	Settings map[string]string `json:"settings,omitempty"`
	// Revision is the Recipe.Revision that the host has; 0 in an entry of a release that did not record it.
	Revision int `json:"revision,omitempty"`
	// Unscheduled is the schedule of a package that qhost switched off and puts back when the recipe is removed.
	Unscheduled []Unscheduled `json:"unscheduled,omitempty"`
	// Journal holds the IDs of the journal entries of the changes that wrote this entry, the newest last.
	Journal []string `json:"journal,omitempty"`
}

// MaxJournalIDs bounds Entry.Journal; the oldest IDs drop out.
const MaxJournalIDs = 10

// State is the content of the state file.
type State struct {
	Format  int              `json:"format"`
	Recipes map[string]Entry `json:"recipes"`
	// Files is what qhost last wrote to the files of recipes, by path. It outlives the entry of a recipe whose files
	// stay when it is removed.
	Files map[string]Written `json:"files,omitempty"`
}

// NewState is an empty state.
func NewState() State { return State{Format: plainFormat, Recipes: map[string]Entry{}} }

// ReadState reads the state file of the host; a host without one has an empty state.
func ReadState() (State, error) {
	data, err := os.ReadFile(StatePath)
	if errors.Is(err, fs.ErrNotExist) {
		return NewState(), nil
	}
	if err != nil {
		return State{}, err
	}
	return ParseState(data)
}

// ParseState reads the state file. An empty file counts as no state; another format number, an unknown field
// or a bad entry is refused and the file is never read in part.
func ParseState(data []byte) (State, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return NewState(), nil
	}
	if err := formatnum.CheckJSON(StatePath, "format", data, StateFormat, plainFormat, 1); err != nil {
		return State{}, err
	}
	var s State
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return State{}, fmt.Errorf("%s cannot be read: %w", StatePath, err)
	}
	if s.Recipes == nil {
		s.Recipes = map[string]Entry{}
	}
	for name, e := range s.Recipes {
		if !NamePattern.MatchString(name) || (e.Origin != OriginInstalled && e.Origin != OriginTakenOver) || e.Revision < 0 || slices.ContainsFunc(e.Unscheduled, func(u Unscheduled) bool { return !u.Valid() }) {
			return State{}, fmt.Errorf("%s holds an entry that is not valid", StatePath)
		}
	}
	for path, w := range s.Files {
		if !w.Valid(path) {
			return State{}, fmt.Errorf("%s holds a file that is not valid", StatePath)
		}
	}
	return s, nil
}

// Marshal writes the state in its stable form.
func (s State) Marshal() ([]byte, error) {
	s.Format = plainFormat
	for _, e := range s.Recipes {
		if len(e.Unscheduled) > 0 {
			s.Format = StateFormat
		}
	}
	b, err := json.MarshalIndent(s, "", "  ")
	return append(b, '\n'), err
}

// With returns a copy of the state with the entry set; a nil entry removes it. The files of a removed package recipe
// stay on the host and in the state, those of a container recipe go.
func (s State) With(name string, e *Entry) State {
	out := State{Format: plainFormat, Recipes: maps.Clone(s.Recipes), Files: maps.Clone(s.Files)}
	if out.Recipes == nil {
		out.Recipes = map[string]Entry{}
	}
	if e == nil {
		delete(out.Recipes, name)
		maps.DeleteFunc(out.Files, func(path string, _ Written) bool { return strings.HasPrefix(path, StackDir(name)+"/") })
	} else {
		out.Recipes[name] = *e
	}
	return out
}
