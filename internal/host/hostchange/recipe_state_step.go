package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// stepRecipeState changes the state file of the recipes (recipe.StatePath) by one entry: Argv is the step, "set"
// or "delete", the recipe name and for "set" the package whose installed version is recorded; "set" takes a
// recipeStateInput on standard input. The file is read and written in place like every file step, so it keeps
// root:qhost and its mode and never follows a link.
const stepRecipeState = "recipe-state"

// recipeStatePath is the state file; tests point it at a temporary tree.
var recipeStatePath = recipe.StatePath

// recipeInstalledVersion reads the installed version of a package for the entry; "" when unknown.
var recipeInstalledVersion = func(pkg string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	v, err := pkgmgr.Installed(ctx, pkgmgr.SystemEnv(), []string{pkg})
	if err != nil {
		return ""
	}
	return v[pkg]
}

// recipeStateInput is the standard input of the "set" verb. It never holds a secret setting.
type recipeStateInput struct {
	Origin recipe.Origin `json:"origin,omitempty"`
	// Packages are the packages this change installed; Journal is the ID of its journal entry.
	Packages []string `json:"packages,omitempty"`
	Journal  string   `json:"journal"`
	// Version is the installed version of a tool without a package.
	Version  string            `json:"version,omitempty"`
	Settings map[string]string `json:"settings,omitempty"`
	// Revision is the revision of the recipe that the host has after this change.
	Revision int `json:"revision,omitempty"`
	// Unscheduled is what the recipe switched off, for "set".
	Unscheduled []recipe.Unscheduled `json:"unscheduled,omitempty"`
	// Files is what this change wrote.
	Files map[string]recipe.Written `json:"files,omitempty"`
}

var journalIDPattern = regexp.MustCompile(`^[0-9A-Za-z.-]{1,64}$`)

// check refuses an input that does not name a journal entry or a package properly.
func (in recipeStateInput) check() error {
	if !journalIDPattern.MatchString(in.Journal) {
		return errors.New("the recorded journal ID is not valid")
	}
	if in.Version != "" && !toolrelease.IsRelease(in.Version) && in.Version != toolrelease.CheckoutVersion {
		return errors.New("the recorded version is not valid")
	}
	for _, p := range in.Packages {
		if err := pkgmgr.ValidPackage(p); err != nil {
			return err
		}
	}
	for _, u := range in.Unscheduled {
		if !u.Valid() {
			return errors.New("the recorded schedule is not valid")
		}
	}
	for path, w := range in.Files {
		if !w.Valid(path) {
			return errors.New("the recorded state of a file is not valid")
		}
	}
	return nil
}

func runRecipeState(c Command, ops fileOps) error {
	if len(c.Argv) < 3 || !recipe.NamePattern.MatchString(c.Argv[2]) {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepRecipeState)
	}
	st, err := readRecipeState()
	if err != nil {
		return err
	}
	if st, err = applyRecipeState(st, c); err != nil {
		return err
	}
	data, err := st.Marshal()
	if err != nil {
		return err
	}
	return writeFile(recipeStatePath, data, ops)
}

// applyRecipeState changes the entry of the recipe Argv[2] as the verb Argv[1] says.
func applyRecipeState(st recipe.State, c Command) (recipe.State, error) {
	name, bad := c.Argv[2], fmt.Errorf("built-in step %s has the wrong arguments", stepRecipeState)
	if c.Argv[1] == stateDelete {
		if len(c.Argv) != 3 {
			return st, bad
		}
		return st.With(name, nil), nil
	}
	var in recipeStateInput
	if err := decodeState(c.Secret, &in); err != nil {
		return st, err
	}
	if err := in.check(); err != nil {
		return st, err
	}
	files := maps.Clone(st.Files)
	if files == nil {
		files = map[string]recipe.Written{}
	}
	maps.Copy(files, in.Files)
	st.Files = files
	switch {
	case c.Argv[1] == stateSet && len(c.Argv) == 4:
		if in.Origin != recipe.OriginInstalled && in.Origin != recipe.OriginTakenOver {
			return st, errors.New("the recorded origin of the recipe is not valid")
		}
		version := in.Version
		if c.Argv[3] != "" { // a container recipe and a release have no package
			version = recipeInstalledVersion(c.Argv[3])
		}
		return st.With(name, &recipe.Entry{Origin: in.Origin, Version: version,
			Packages: in.Packages, Settings: in.Settings, Revision: in.Revision,
			Unscheduled: in.Unscheduled, Journal: []string{in.Journal}}), nil
	case c.Argv[1] == stateConfigure && len(c.Argv) == 3:
		e, ok := st.Recipes[name]
		if !ok {
			return st, fmt.Errorf("the recipe %s is not in the state file", name)
		}
		e.Settings, e.Revision = in.Settings, in.Revision
		e.Packages = append(e.Packages, in.Packages...)
		e.Journal = append(e.Journal, in.Journal)
		if n := len(e.Journal) - recipe.MaxJournalIDs; n > 0 {
			e.Journal = e.Journal[n:]
		}
		return st.With(name, &e), nil
	}
	return st, bad
}

// readRecipeState reads the state file without root rights; a missing file is an empty state.
func readRecipeState() (recipe.State, error) {
	cur, err := captureFile(recipeStatePath)
	if err != nil {
		return recipe.State{}, err
	}
	return recipe.ParseState(cur.Content)
}

// The verbs of stepRecipeState.
const (
	stateSet       = "set"
	stateConfigure = "configure"
	stateDelete    = "delete"
)

// stateCommand is the command that changes the entry of a recipe in the state file; in is nil for stateDelete.
func stateCommand(verb, name, pkg string, in *recipeStateInput) (Command, error) {
	cmd := Command{Argv: []string{stepRecipeState, verb, name}, Builtin: true}
	if in == nil {
		return cmd, nil
	}
	input, err := json.Marshal(in)
	if err != nil {
		return Command{}, err
	}
	cmd.Secret, cmd.SecretLabel = input, recordedStateLabel
	if verb == stateSet {
		cmd.Argv = append(cmd.Argv, pkg)
	}
	return cmd, nil
}

// statePlan is the part that changes the entry of a recipe in the state file. Its undo writes the previous file
// back, or removes the file when this change created it. input builds what the entry gets, from the run: the
// journal ID and the packages the change installed are known only then, so the command is resolved after the
// capture; the preview shows it without them. input is nil for stateDelete. then are further changes of the file.
func statePlan(verb, name, pkg string, input func(ctx context.Context) recipeStateInput, then ...Command) (Plan, error) {
	build := func(ctx context.Context) ([]Command, error) {
		var in *recipeStateInput
		if input != nil {
			v := input(ctx)
			in = &v
		}
		c, err := stateCommand(verb, name, pkg, in)
		return append([]Command{c}, then...), err
	}
	preview, err := build(context.Background())
	if err != nil {
		return Plan{}, err
	}
	var state fileState
	return Plan{
		Commands:     preview,
		Resolve:      build,
		PartialSteps: true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			st, err := captureFile(recipeStatePath)
			if err != nil {
				return nil, err
			}
			cmds, err := build(ctx)
			if err != nil {
				return nil, err
			}
			if err := st.writesState(ctx, cmds); err != nil {
				return nil, err
			}
			state = st
			return json.Marshal(st)
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(recipeStatePath)
			if err != nil {
				return nil, err
			}
			state.After = &after
			return json.Marshal(state)
		},
		Check: func(ctx context.Context) error {
			if input == nil {
				return checkRecipeState(verb, name, nil)
			}
			in := input(ctx)
			return checkRecipeState(verb, name, &in)
		},
	}, nil
}

func checkRecipeState(verb, name string, in *recipeStateInput) error {
	st, err := readRecipeState()
	if err != nil {
		return err
	}
	got, ok := st.Recipes[name]
	switch {
	case verb == stateDelete && ok:
		return fmt.Errorf("%s still lists the recipe %s", recipeStatePath, name)
	case verb != stateDelete && !ok:
		return fmt.Errorf("%s does not list the recipe %s", recipeStatePath, name)
	case verb == stateSet && got.Origin != in.Origin:
		return fmt.Errorf("%s lists the recipe %s with the wrong origin", recipeStatePath, name)
	case verb == stateConfigure && !maps.Equal(got.Settings, in.Settings):
		return fmt.Errorf("%s holds other settings for %s than the ones set", recipeStatePath, name)
	case verb != stateDelete && got.Revision != in.Revision:
		return fmt.Errorf("%s holds another revision of %s than the one set", recipeStatePath, name)
	}
	return nil
}
