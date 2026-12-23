package profilehost

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

func TestRecipesAreAtLeastTheNamedOnes(t *testing.T) {
	led := recipe.Detection{Status: recipe.Installed, Entry: &recipe.Entry{Origin: recipe.OriginInstalled}}
	there := recipe.Detection{Status: recipe.Foreign}
	for name, c := range map[string]struct {
		found  map[string]recipe.Detection
		wanted []string
		steps  []profile.Step
		open   []string
	}{
		"missing": {nil, []string{recipes.Fail2banRecipeName},
			[]profile.Step{{Action: hostchange.ActionRecipeInstall, Args: []string{recipes.Fail2banRecipeName}}}, nil},
		"foreign": {map[string]recipe.Detection{recipes.Fail2banRecipeName: there}, []string{recipes.Fail2banRecipeName},
			[]profile.Step{{Action: hostchange.ActionRecipeTakeOver, Args: []string{recipes.Fail2banRecipeName}}}, nil},
		"led": {map[string]recipe.Detection{recipes.Fail2banRecipeName: led}, []string{recipes.Fail2banRecipeName}, nil, nil},
		"more on the host": {map[string]recipe.Detection{recipes.Fail2banRecipeName: led, recipes.DockerRecipeName: there},
			[]string{recipes.Fail2banRecipeName}, nil, nil},
		"container without docker": {nil, []string{recipe.CaddyRecipeName}, nil, []string{recipe.CaddyRecipeName}},
		"container with docker and no deploy service": {map[string]recipe.Detection{recipes.DockerRecipeName: led},
			[]string{recipe.CaddyRecipeName},
			[]profile.Step{{Action: hostchange.ActionRecipeInstall, Args: []string{recipe.CaddyRecipeName, hostchange.OptionEnableDeploy}}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			needs, err := recipePlanner(firstsetup.Facts{Recipes: c.found, Bans: true, Backend: "apt", NoDeploy: true})(c.wanted)
			if err != nil {
				t.Fatal(err)
			}
			var steps []profile.Step
			var open []string
			for _, n := range needs {
				if n.Open != "" {
					open = append(open, n.Recipe)
				} else {
					steps = append(steps, n.Step)
				}
			}
			same := func(a, b profile.Step) bool { return a.Action == b.Action && slices.Equal(a.Args, b.Args) }
			if !slices.EqualFunc(steps, c.steps, same) || !slices.Equal(open, c.open) {
				t.Fatalf("needs %+v", needs)
			}
		})
	}
	if _, err := recipePlanner(firstsetup.Facts{})([]string{"demo-unknown"}); err == nil {
		t.Error("an unknown recipe was planned")
	}
}
