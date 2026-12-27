package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

const (
	// stepReleaseInstall writes the release of the recipe Argv[1] to the home of the user Argv[2], or for the whole host
	// when that is empty: the verified archive on standard input, none over a file that is there. Without standard input,
	// for the undo of a removal, it downloads and verifies the version Argv[3] itself.
	stepReleaseInstall = "tool-release-install"
	// stepReleaseRemove removes the files of the releaseState on standard input, each only with the content it names.
	stepReleaseRemove = "tool-release-remove"
)

// releaseRecipes are the recipes of this build and releaseEnv reads this host for the steps; tests replace both.
var (
	releaseRecipes = recipes.Default
	releaseEnv     = pkgmgr.SystemEnv
)

// releaseLookTimeout bounds looking at the host while an undo is built.
const releaseLookTimeout = time.Minute

// releaseOf returns the release and the target of a recorded state.
func releaseOf(st releaseState) (*releaseRun, error) {
	rec, ok := releaseRecipes().Get(st.Recipe)
	rel, isRelease := rec.Release()
	if !ok || !isRelease {
		return nil, fmt.Errorf("the recorded recipe %q is not a tool with a release", st.Recipe)
	}
	t, err := toolrelease.Resolve(toolrelease.Accounts(releaseEnv().FS), rel, st.User, 0)
	return &releaseRun{rec: rec, rel: rel, target: t, state: st}, err
}

func runReleaseStep(ctx context.Context, c Command) error {
	if len(c.Argv) != 4 {
		return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	st := releaseState{Recipe: c.Argv[1], User: c.Argv[2], Version: c.Argv[3]}
	r, err := releaseOf(st)
	if err != nil {
		return err
	}
	if c.Argv[0] == stepReleaseRemove {
		if err := decodeState(c.Secret, &st); err != nil {
			return err
		}
		return toolrelease.Remove(ctx, r.target, r.rel, st.Files, st.Folders)
	}
	archive := c.Secret
	if len(archive) == 0 {
		f, err := toolrelease.Fetch(ctx, r.rel, st.Version)
		if err != nil {
			return err
		}
		archive = f.Archive
	}
	return toolrelease.Install(ctx, r.target, r.rel, archive)
}

func releaseCommand(step string, st releaseState) (Command, error) {
	in, err := json.Marshal(st)
	return Command{Argv: releaseArgv(step, st), Builtin: true, Secret: in, SecretLabel: recordedStateLabel}, err
}

// inverseRelease takes an install back, or brings back what a removal took away.
func inverseRelease(ps recipePartState) (Plan, error) {
	var st releaseState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if len(st.Files) == 0 {
		return Plan{}, nil
	}
	r, err := releaseOf(st)
	if errors.Is(err, toolrelease.ErrNoUser) {
		return Plan{}, nil // the home went with the user
	}
	if err != nil {
		return Plan{}, err
	}
	if ps.Kind == partReleaseRemove {
		return Plan{Commands: []Command{{Argv: releaseArgv(stepReleaseInstall, st), Builtin: true}}}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), releaseLookTimeout)
	defer cancel()
	rep, err := r.look(ctx)
	if err != nil {
		return Plan{}, err
	}
	rep.Unit = rep.Unit && !st.Unit
	if st.Done {
		// Refused here, before the undo of another part runs.
		if st.Files, err = r.removable(rep, st.Files); err != nil {
			return Plan{}, err
		}
	} else {
		// Only what this change wrote; anything else came from somebody else meanwhile.
		st.Files = onlyWritten(rep, st.Files)
	}
	c, err := releaseCommand(stepReleaseRemove, st)
	return Plan{Commands: []Command{c}}, err
}

// cutOffReleaseRemoval leaves in the state what is gone.
func cutOffReleaseRemoval(ctx context.Context, st *releaseState) error {
	rec, _ := releaseRecipes().Get(st.Recipe)
	rel, ok := rec.Release()
	if !ok {
		return nil
	}
	err := st.keepGone(ctx, releaseEnv().FS, rel)
	if errors.Is(err, toolrelease.ErrNoUser) {
		return nil
	}
	return err
}

// planRelease plans an action on the release of a recipe; ok is false for every other recipe.
func (a recipeActions) planRelease(id string, rec recipe.Recipe, values map[string]string) (plan Plan, ok bool, err error) {
	rel, ok := rec.Release()
	if !ok {
		return Plan{}, false, nil
	}
	r := &releaseRun{a: a, rec: rec, rel: rel, values: map[string]string{}}
	maps.Copy(r.values, values)
	switch id {
	case ActionRecipeInstall:
		plan, err = r.planInstall()
	case ActionRecipeTakeOver:
		plan, err = r.planTakeOver()
	case ActionRecipeRemove:
		plan, err = r.planRemove()
	default:
		err = Refusef("%s has nothing to set up after its install. To have it for another user, remove it and install it again", rec.Name)
	}
	plan.NoRevertAfter = "the service that takes changes back can neither act as a user nor download"
	return plan, true, err
}
