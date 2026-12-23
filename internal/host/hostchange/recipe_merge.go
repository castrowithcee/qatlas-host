package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// withHost adds the distribution, release and RHEL major version of the host to the settings, for a package source that names them.
func (a recipeActions) withHost(values map[string]string) map[string]string {
	d, c := pkgmgr.DistroFacts(a.env.FS)
	_, major := pkgmgr.RHELFacts(a.env.FS)
	out := map[string]string{recipe.HostDistro: d, recipe.HostCodename: c, recipe.HostRHELMajor: major}
	for k, v := range values {
		out[k] = v
	}
	return out
}

// mergeParts is the part of a Merge step: the merge into the file as it is when the change runs.
func mergeParts(rec recipe.Recipe, m recipe.Merge, backend string, values map[string]string) ([]recipePart, error) {
	var render recipe.Recipe
	render.Name, render.Templates, render.Settings, render.Steps = rec.Name, rec.Templates, rec.Settings, []recipe.Step{m}
	files, err := render.Files(backend, values)
	if err != nil {
		return nil, Argf("%v", err)
	}
	return mergePart(m.Path, files[0].Content)
}

// mergePart writes the merge of patch into the JSON file at path. The merge is made at capture, from the file as
// it is then, so a file that changed since the preview is not overwritten; the preview shows the patch. The file
// may be missing, then it is written new; when its folder is missing, the tool runs with its defaults and nothing
// is written. The undo is the one of a file write.
func mergePart(path string, patch []byte) ([]recipePart, error) {
	preview, err := planFileWrite(FileArgs(path), patch)
	if err != nil {
		return nil, err
	}
	var (
		state  fileState
		merged []byte
		skip   bool
	)
	return []recipePart{{partFile, Plan{
		Sentence: fmt.Sprintf("Merge the settings of the recipe into %s: what is in the file stays as it is, only missing "+
			"settings are added, and \"iptables\" is never turned off.", path),
		Commands:     preview.Commands,
		PartialSteps: true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			var err error
			skip = false
			if _, err = os.Lstat(filepath.Dir(path)); errors.Is(err, fs.ErrNotExist) {
				skip = true
				return json.RawMessage(noFileState), nil
			}
			if state, err = captureFile(path); err != nil {
				return nil, err
			}
			if merged, err = recipe.MergeJSON(state.Content, patch); err != nil {
				return nil, Refusef("%s %v", path, err)
			}
			state.writes(ctx, merged)
			return json.Marshal(state)
		},
		Resolve: func(context.Context) ([]Command, error) {
			if skip || bytes.Equal(merged, state.Content) {
				return nil, nil
			}
			w, err := planFileWrite(FileArgs(path), merged)
			return w.Commands, err
		},
		Seal: func(context.Context) (json.RawMessage, error) {
			if skip {
				return json.RawMessage(noFileState), nil
			}
			after, err := resultOf(path)
			if err != nil {
				return nil, err
			}
			state.After = &after
			return json.Marshal(state)
		},
		Check: func(context.Context) error {
			if skip || bytes.Equal(merged, state.Content) {
				return nil
			}
			return checkWritten(state, merged)
		},
	}}}, nil
}
