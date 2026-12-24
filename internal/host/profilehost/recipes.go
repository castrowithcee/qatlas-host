package profilehost

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// readRecipes reads the recipes of the host. Unlike the first setup it fails where a recipe cannot be read, so that a
// tool that is there is never planned as missing.
func readRecipes(ctx context.Context, env pkgmgr.Env, deployed bool) (profile.RecipePlanner, error) {
	st, err := recipe.ReadState()
	if errors.Is(err, fs.ErrPermission) {
		return nil, fmt.Errorf("run 'sudo qhost profile compare': %w", err)
	}
	if err != nil {
		return nil, err
	}
	found, err := firstsetup.DetectRecipes(ctx, env, st)
	if err != nil {
		return nil, err
	}
	return recipePlanner(firstsetup.Facts{Recipes: found, Bans: pkgmgr.Detect(env) != nil,
		Backend: pkgmgr.BackendName(env), NoDeploy: !deployed}), nil
}

// recipePlanner plans wanted recipes on a host with these facts as the setup from a file does.
func recipePlanner(f firstsetup.Facts) profile.RecipePlanner {
	return func(names []string) ([]profile.RecipeNeed, error) {
		changes, err := firstsetup.State{Facts: f}.PlanRecipes(names)
		if err != nil {
			return nil, err
		}
		out := make([]profile.RecipeNeed, len(changes))
		for i, c := range changes {
			out[i] = profile.RecipeNeed{Recipe: c.Recipe, TakeOver: c.TakeOver, Open: c.Open,
				Step: profile.Step{Action: c.Action.ID, Args: c.Action.Args}}
		}
		return out, nil
	}
}
