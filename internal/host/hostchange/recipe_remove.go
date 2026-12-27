package hostchange

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func (a recipeActions) planRemove(args []string) (Plan, error) {
	rec, _, files, err := a.parseFiles(ActionRecipeRemove, args, true)
	if err != nil {
		return Plan{}, err
	}
	if p, ok, err := a.planRelease(ActionRecipeRemove, rec, nil); ok {
		return p, err
	}
	run := &recipeRun{}
	parts, tail, err := a.removeParts(rec, run, files)
	if err != nil {
		return Plan{}, err
	}
	state, err := statePlan(stateDelete, rec.Name, "", nil)
	if err != nil {
		return Plan{}, err
	}
	parts = append(parts, recipePart{partState, state})
	return composePlan(describe(rec, "Remove", nil, tail, parts), files.checked(a.guard(rec, run, wantLed(rec, true))), parts), nil
}

// removeParts are the parts that undo the blocks of the recipe, and the closing sentence of the action.
func (a recipeActions) removeParts(rec recipe.Recipe, run *recipeRun, files *recipeFiles) ([]recipePart, string, error) {
	if _, ok := rec.Stack(); ok {
		const stays = "The volumes and the data the stack keeps in its folder stay, and so does its folder."
		if p, isProxy := proxyOf(rec.Name); isProxy {
			return proxyRemoveParts(rec, p, files), stays, nil
		}
		modules, err := a.moduleRemoveParts(rec, files)
		return append(stackRemoveParts(rec, files), modules...), stays, err
	}
	var parts []recipePart
	for _, s := range rec.Steps {
		switch s.(type) {
		case recipe.TailscaleUp:
			parts = append(parts, logoutPart(run))
		case recipe.CrowdSecReader:
			parts = append(parts, readerRemovePart(rec))
		}
	}
	units := rec.Units()
	for i := len(units) - 1; i >= 0; i-- {
		p, err := a.serviceDownPart(units[i], run)
		if err != nil {
			return nil, "", err
		}
		parts = append(parts, p)
	}
	own, err := a.ownRemoveParts(rec, files)
	if err != nil {
		return nil, "", err
	}
	pk, err := a.pkgRemovePart(rec, run)
	tail := "Only what qhost installed is removed: for a recipe it took over, that is nothing, and it only ends its lead. " +
		"Configuration files and package sources that qhost wrote stay, so a later install finds them."
	parts = append(append(parts, own...), pk)
	if hasStep[recipe.OwnFile](rec) {
		tail = "Only what qhost installed is removed, and for a recipe it took over none of its packages. The configuration and data " +
			"of qhost are deleted; those of the tool stay."
	}
	if hasStep[recipe.Unschedule](rec) {
		parts = append(parts, reschedulePart(run))
	}
	return parts, tail, err
}

// hasStep says rec has a step of the kind S.
func hasStep[S recipe.Step](rec recipe.Recipe) bool {
	return slices.ContainsFunc(rec.Steps, func(s recipe.Step) bool { _, ok := s.(S); return ok })
}
