package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// OptionReplaceChanged starts the argument of a recipe action or of proxy.switch that lets it overwrite or remove one
// file although it was changed by hand: OptionReplaceChanged + version + ":" + path, as FileChange.Option builds it. The
// version is the one of the content that was shown, so the choice is void once the file changes again. Only a person may
// give it: a proposal with it is refused.
const OptionReplaceChanged = "--replace-changed="

// FileChange is a file of a recipe that was changed since qhost wrote it, and that the refused change would overwrite or
// remove.
type FileChange struct {
	Path string `json:"path"`
	// Version names the content that Diff shows.
	Version string `json:"version"`
	// Remove says the change removes the file instead of writing it.
	Remove bool `json:"remove,omitempty"`
	// Uncommitted says that the change of a file to remove is not committed. The deploy service stops no stack with such a
	// change, so it must be committed or discarded first, and Option alone does not help.
	Uncommitted bool `json:"uncommitted,omitempty"`
	// Diff compares the file with what qhost writes, or with what it wrote where it removes the file: "-" starts a line
	// that is lost, "+" one of qhost and " " one of both. Values that may be secret are masked.
	Diff []string `json:"diff"`
}

// Option is the argument that lets the change go on with this file as it was shown.
func (c FileChange) Option() string { return OptionReplaceChanged + c.Version + ":" + c.Path }

var fileVersionPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// cutReplaceChanged takes every OptionReplaceChanged from the arguments and returns the versions by path.
func cutReplaceChanged(args []string) (rest []string, replace map[string]string, err error) {
	replace = map[string]string{}
	for _, a := range args {
		v, ok := strings.CutPrefix(a, OptionReplaceChanged)
		if !ok {
			rest = append(rest, a)
			continue
		}
		version, path, _ := strings.Cut(v, ":")
		if !fileVersionPattern.MatchString(version) || checkCleanPath(path) != nil {
			return nil, nil, Argf("%s takes the version of a changed file, a colon and its path, as the refusal of the change gives them", OptionReplaceChanged)
		}
		replace[path] = version
	}
	return rest, replace, nil
}

// recipeFile is one file that an action writes or removes.
type recipeFile struct {
	path string
	// next is the content the change writes; the check of the files puts higher versions of images into it. nil removes
	// the file.
	next []byte
	// fresh says that another check of the action makes sure that nothing is there.
	fresh bool
	state fileState
}

// recipeFiles are the files of one recipe that an action writes or removes. checked compares them with what qhost last
// wrote before anything runs, and the parts then write and remove them only in the state that was compared.
type recipeFiles struct {
	rec     recipe.Recipe
	backend string
	// facts adds the facts of the host to the settings.
	facts   func(map[string]string) map[string]string
	replace map[string]string
	// install says that a file without a trace of qhost belongs to somebody else.
	install bool
	list    []*recipeFile
	images  recipe.Images
}

func (a recipeActions) filesOf(rec recipe.Recipe, replace map[string]string) *recipeFiles {
	return &recipeFiles{rec: rec, backend: pkgmgr.BackendName(a.env), facts: a.withHost, replace: replace}
}

// parseFiles is parse for an action that writes or removes the files of the recipe, which also takes OptionReplaceChanged.
func (a recipeActions) parseFiles(id string, args []string, noSettings bool) (recipe.Recipe, map[string]string, *recipeFiles, error) {
	args, replace, err := cutReplaceChanged(args)
	if err != nil {
		return recipe.Recipe{}, nil, nil, err
	}
	rec, values, err := a.parse(id, args, noSettings)
	return rec, values, a.filesOf(rec, replace), err
}

// sentence adds to what a part says about path that a change by hand is given up.
func (f *recipeFiles) sentence(text string, paths ...string) string {
	for _, p := range paths {
		if _, ok := f.replace[p]; ok {
			text += fmt.Sprintf(" The change that was made to %s by hand is given up; undo brings it back.", p)
		}
	}
	return text
}

// stepParts writes the files of one step of the recipe.
func (f *recipeFiles) stepParts(s recipe.Step, values map[string]string) ([]recipePart, error) {
	render := recipe.Recipe{Name: f.rec.Name, Templates: f.rec.Templates, Settings: f.rec.Settings, Steps: []recipe.Step{s}}
	files, err := render.Files(f.backend, values)
	if errors.Is(err, recipe.ErrNoSource) {
		return nil, Refusef("%s has no package source for %s", f.rec.Name, f.backend)
	}
	if errors.Is(err, recipe.ErrUnknownRelease) {
		return nil, Refusef("%s needs a Debian or Ubuntu release that /etc/os-release names; this host does not", f.rec.Name)
	}
	if err != nil {
		return nil, Argf("%v", err)
	}
	var parts []recipePart
	for _, r := range files {
		p, err := f.writePart(r, false)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
	}
	return parts, nil
}

// writePart writes one file of the recipe, only while it is as the check of the files read it.
func (f *recipeFiles) writePart(r recipe.RenderedFile, fresh bool) (recipePart, error) {
	plan, err := planFileWrite(FileArgs(r.Path), r.Content)
	if err != nil {
		return recipePart{}, err
	}
	file := &recipeFile{path: r.Path, next: r.Content, fresh: fresh}
	f.list = append(f.list, file)
	plan.Sentence = f.sentence(fmt.Sprintf("Write %s from the recipe.", r.Path), r.Path)
	write := plan.Commands[0]
	plan.Resolve = func(context.Context) ([]Command, error) {
		was := ""
		if file.state.Existed {
			was = sha256Hex(file.state.Content)
		}
		input, err := json.Marshal(writeInput{Content: file.next, Was: &was})
		c := write
		c.Secret = input
		return []Command{c}, err
	}
	plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		file.state.Wrote = sha256Hex(file.next)
		file.state.writes(ctx, file.next)
		return json.Marshal(file.state)
	}
	plan.Seal = func(context.Context) (json.RawMessage, error) {
		after, err := resultOf(r.Path)
		// A failed change may have left the file without its folder, which a later step would have made.
		if err != nil && !errors.As(err, new(missingFolderError)) {
			return nil, err
		}
		file.state.After = &after
		return json.Marshal(file.state)
	}
	plan.Check = func(context.Context) error { return checkWritten(file.state, file.next) }
	return recipePart{partFile, plan}, nil
}

// removeCommands remove the files at paths, each only with the content that the check of the files read.
func (f *recipeFiles) removeCommands(paths []string) ([]Command, error) {
	var cmds []Command
	for _, file := range f.list {
		for _, p := range paths {
			if p != file.path {
				continue
			}
			input, err := json.Marshal(removeInput{Was: sha256Hex(file.state.Content)})
			if err != nil {
				return nil, err
			}
			cmds = append(cmds, Command{Argv: []string{stepFileRemove, p}, Builtin: true, Secret: input, SecretLabel: recordedStateLabel})
		}
	}
	return cmds, nil
}

// marks are the entries of the state file for the files that the action writes.
func (f *recipeFiles) marks() map[string]recipe.Written {
	out := map[string]recipe.Written{}
	for _, file := range f.list {
		if file.next != nil {
			out[file.path] = f.images.Mark(file.path, file.next)
		}
	}
	return out
}

// sealRemoved leaves out of the journal what a removal that failed did not remove because it was changed meanwhile, so
// that taking the change back does not meet it.
func sealRemoved(states []removeState) ([]removeState, error) {
	kept := []removeState{}
	for _, st := range states {
		now, err := resultOf(st.Path)
		if err != nil {
			return nil, err
		}
		if !now.Exists || (len(st.Entries) == 1 && now.SHA256 == sha256Hex(st.Entries[0].Content)) {
			kept = append(kept, st)
		}
	}
	return kept, nil
}

// fileStamp changes with every write to the file; empty when there is none.
func fileStamp(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("the identity of %s cannot be read", path)
	}
	return fmt.Sprintf("%d %d.%d", st.Ino, st.Ctim.Sec, st.Ctim.Nsec), nil
}
