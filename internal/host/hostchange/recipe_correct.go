package hostchange

import (
	"context"
	"encoding/json"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ActionRecipeCorrect is "recipe.correct <recipe>": it brings a tool that qhost leads to what this release sets up, with
// the settings in the state file. Secret settings are not read: they stay where they are. It also takes
// OptionReplaceChanged. Only a person runs it, because services restart.
const ActionRecipeCorrect = "recipe.correct"

func (a recipeActions) planCorrect(args []string) (Plan, error) {
	rec, _, files, err := a.parseFiles(ActionRecipeCorrect, args, true)
	if err != nil {
		return Plan{}, err
	}
	st, err := readRecipeState()
	if err != nil {
		return Plan{}, err
	}
	e, led := st.Recipes[rec.Name]
	if !led {
		return Plan{}, wantLed(rec, false)(recipe.Detection{})
	}
	pending := rec.Pending(recipe.Detection{Status: recipe.Status(e.Origin), Entry: &e}, st, a.env)
	if pending.State() == "" {
		return Plan{}, Refusef("%s is as this release of qhost sets it up, so there is nothing to correct. qhost changed nothing", rec.Name)
	}
	values, err := rec.Check(e.Settings)
	if err != nil {
		return Plan{}, Refusef("the stored settings of %s do not fit this release of qhost: %v. Set them with: sudo qhost software configure %s", rec.Name, err, rec.Name)
	}
	run := &recipeRun{}
	parts, err := a.correctParts(rec, values, pending, run, files)
	if err != nil {
		return Plan{}, err
	}
	state, err := statePlan(stateConfigure, rec.Name, "", func(ctx context.Context) recipeStateInput {
		return recipeStateInput{Packages: run.installed, Journal: EntryID(ctx), Settings: values, Revision: rec.Revision, Files: files.marks()}
	})
	if err != nil {
		return Plan{}, err
	}
	parts = append(parts, recipePart{partState, state})
	guard := a.guard(rec, run, func(d recipe.Detection) error {
		if err := wantLed(rec, pending.Setup)(d); err != nil {
			return err
		}
		if d.Entry.Revision != e.Revision || !maps.Equal(d.Entry.Settings, e.Settings) {
			return Refusef("the settings of %s changed meanwhile. qhost changed nothing; try again", rec.Name)
		}
		return nil
	})
	tail := "These are the stored settings; secret settings stay where they are."
	return composePlan(describe(rec, "Apply the corrections of this release of qhost to", values, tail, parts), files.checked(guard), parts), nil
}

// correctParts are what recipe.configure does, without the parts for given secrets, after what only an install does where
// the correction needs that. The first part changes nothing and names the corrections.
func (a recipeActions) correctParts(rec recipe.Recipe, values map[string]string, p recipe.Pending, run *recipeRun, files *recipeFiles) ([]recipePart, error) {
	what := []string{"What it corrects:"}
	for _, c := range p.Changes {
		what = append(what, c.EN)
	}
	if p.Unread != "" {
		what = append(what, "Only root can tell from "+p.Unread+" whether there is more.")
	}
	if _, container := rec.Stack(); container {
		what = append(what, "The containers of the stack "+rec.Name+" are made again when its files change, so it is away for a moment.")
	}
	parts := []recipePart{{partVerify, Plan{Sentence: strings.Join(what, " ")}}}
	var start []recipePart
	if p.Setup {
		setup, up, err := a.setupParts(rec, values, run, files)
		if err != nil {
			return nil, err
		}
		parts, start = append(parts, setup...), up
	}
	writes, after, err := a.configureParts(rec, values, files)
	if err != nil {
		return nil, err
	}
	parts = append(append(parts, writes...), append(start, after...)...)
	return slices.DeleteFunc(parts, func(part recipePart) bool {
		return part.kind == partLogin || part.kind == partStackSecrets || (part.kind == partRestart && !rec.WritesFiles())
	}), nil
}

// setupParts write the package sources of the recipe, install the packages that are missing and, in up, start its
// services, which does nothing to one that runs already.
func (a recipeActions) setupParts(rec recipe.Recipe, values map[string]string, run *recipeRun, files *recipeFiles) (parts, up []recipePart, err error) {
	for _, s := range rec.Steps {
		var ps []recipePart
		switch st := s.(type) {
		case recipe.Source:
			ps, err = a.installParts(rec, s, values, run, files)
		case recipe.EPEL:
			ps, err = a.epelAgainParts(rec, st, values, files)
		case recipe.Package:
			ps, err = a.missingPackageParts(st, run)
		case recipe.Service:
			var p recipePart
			p, err = a.serviceUpPart(st.Unit)
			up = append(up, p)
		}
		if err != nil {
			return nil, nil, err
		}
		parts = append(parts, ps...)
	}
	return parts, up, nil
}

// epelAgainParts write the EPEL source again where it is the one of qhost, and set it up where the host has none.
func (a recipeActions) epelAgainParts(rec recipe.Recipe, st recipe.EPEL, values map[string]string, files *recipeFiles) ([]recipePart, error) {
	if _, err := fs.Stat(a.env.FS, strings.TrimPrefix(recipe.RepoPath(recipe.EPELName), "/")); err != nil {
		return a.epelParts(rec, st, values, files)
	}
	parts, err := files.stepParts(st, a.withHost(values))
	if err != nil || len(parts) == 0 {
		return nil, err
	}
	refresh, err := a.refreshPart()
	return append(parts, refresh), err
}

// missingPackageParts are pkgInstallPart for a tool that is there: that no package is missing is fine.
func (a recipeActions) missingPackageParts(p recipe.Package, run *recipeRun) ([]recipePart, error) {
	part, err := a.pkgInstallPart(p, run)
	part.plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		_, missing, err := a.installedAmong(ctx, p.Names)
		if err != nil {
			return nil, err
		}
		run.installed = missing
		return json.Marshal(recipePkgState{Names: missing})
	}
	return []recipePart{part}, err
}
