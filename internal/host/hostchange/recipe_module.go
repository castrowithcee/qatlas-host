package hostchange

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	partModuleLoad   = "module-load"
	partModuleRemove = "module-remove"
)

// moduleParts writes the file that loads the module at boot and loads it now; none where the host needs neither.
func (a recipeActions) moduleParts(m recipe.KernelModule, values map[string]string, files *recipeFiles) ([]recipePart, error) {
	parts, err := files.stepParts(m, a.withHost(values))
	if err != nil || len(parts) == 0 {
		return nil, err
	}
	path := recipe.ModulePath(m.Name)
	parts[0].plan.Sentence = files.sentence(fmt.Sprintf("Write %s, so that this host loads the kernel module %s at every boot: "+
		"on this release SELinux does not let the container load it itself.", path, m.Name), path)
	load := Plan{
		Sentence: fmt.Sprintf("Load the kernel module %s now with modprobe. qhost never unloads it, because something else may use it.", m.Name),
		Commands: []Command{{Argv: []string{"modprobe", "--", m.Name}}},
	}
	return append(parts, recipePart{partModuleLoad, load}), nil
}

// moduleRemoveParts removes the module files of the recipe that qhost wrote, as its state file records; any other
// file stays, and so does every loaded module.
func (a recipeActions) moduleRemoveParts(rec recipe.Recipe, files *recipeFiles) ([]recipePart, error) {
	if pkgmgr.BackendName(a.env) != "dnf" {
		return nil, nil
	}
	var parts []recipePart
	for _, s := range rec.Steps {
		m, ok := s.(recipe.KernelModule)
		if !ok {
			continue
		}
		st, err := readRecipeState()
		if err != nil {
			return nil, err
		}
		path := recipe.ModulePath(m.Name)
		if _, ours := st.Files[path]; !ours {
			continue
		}
		run := &stackRun{}
		part := stackRemoveFilesPart([]string{path}, run, files)
		part.kind = partModuleRemove
		part.plan.Sentence = files.sentence(fmt.Sprintf("Remove %s, so that this host no longer loads the kernel module %s at boot "+
			"for %s. The loaded module stays: qhost unloads none, because something else may use it.", path, m.Name, rec.Name), path)
		capture := part.plan.Capture
		part.plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
			run.existing = existingOf([]string{path})
			return capture(ctx)
		}
		parts = append(parts, part)
	}
	return parts, nil
}

// inverseModuleRemove puts a removed module file back.
func inverseModuleRemove(prev json.RawMessage) (Plan, error) {
	plan, err := inverseStackFiles(prev)
	plan.Sentence = "Put the removed file that loads the kernel module at boot back as it was."
	return plan, err
}
