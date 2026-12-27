package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// overRecipeCases are the questions of overCases that install a container recipe.
func overRecipeCases(t *testing.T) map[string]func(b func(*fakeBackend)) *Model {
	return map[string]func(func(*fakeBackend)) *Model{
		"install a container recipe": func(p func(*fakeBackend)) *Model {
			m := containerRecipeModel(t, p)
			send(m, "I", "ctrl+s")
			return m
		},
		"install a collection": func(p func(*fakeBackend)) *Model {
			m, _ := collectionModel(t, i18n.English, wideWidth, 60, fakePackages{}, recipe.NewState())
			p(m.backend.(*fakeBackend))
			markRecipe(t, m, collectionPrefix+recipes.WebHostName)
			send(m, "I", "ctrl+s")
			return m
		},
		"install a recipe of the profile": func(p func(*fakeBackend)) *Model {
			m, _ := driftModel(t, i18n.English, &fakeCompare{res: control.ProfileCompareResult{Blocks: []control.ProfileDrift{
				drift("updates", profile.StatusDiffers, "demo", control.ProfileStep{Action: hostchange.ActionRecipeInstall, Args: []string{recipe.CaddyRecipeName}})}}})
			m.hostReg = nil
			p(m.backend.(*fakeBackend))
			send(m, "e")
			return m
		},
	}
}

// containerRecipeModel marks the container test recipe on a host without it.
func containerRecipeModel(t *testing.T, prepare func(*fakeBackend)) *Model {
	m, _ := softwareModel(t, i18n.English, wideWidth, 60)
	prepare(m.backend.(*fakeBackend))
	m.sw.src = func(ctx context.Context) (softwareRead, error) {
		return detectRecipes(ctx, softwareRegistry(t), fakePackages{}, recipe.NewState(), "apt")
	}
	send(m, "R")
	markRecipe(t, m, recipes.TestStackRecipeName)
	return m
}

func TestARecipeThatBringsNoNewStackNamesNoLimit(t *testing.T) {
	m := containerRecipeModel(t, limitsAt(20, 20, 10))
	m.snap.status.Engine.Stacks = append(m.snap.status.Engine.Stacks, control.StackStatus{Name: recipes.TestStackRecipeName})
	send(m, "I", "ctrl+s")
	if m.modal == nil || strings.Contains(flat(m.render()), "goes over") {
		t.Fatalf("a stack the service remembers counts as new:\n%s", m.render())
	}
	m, _ = softwareModel(t, i18n.English, wideWidth, 60)
	b := m.backend.(*fakeBackend)
	limitsAt(20, 20, 10)(b)
	markRecipe(t, m, recipes.TestRecipeName)
	send(m, "I", "ctrl+s")
	if m.modal == nil || b.called("limits") != 0 {
		t.Fatalf("a recipe without a stack asks for the limits:\n%s", m.render())
	}
}
