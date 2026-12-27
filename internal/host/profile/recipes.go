package profile

import (
	"context"
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The differences of the block recipes, each followed by the name of the recipe, which the interface translates.
const (
	RecipeMissing = "missing recipe: "
	RecipeForeign = "recipe there without qhost: "
	// RecipeByHand marks a recipe without a step; the reason follows the name in parentheses.
	RecipeByHand = "recipe to set up under Software > Recipes: "
)

// RecipeNeed is what one wanted recipe still needs.
type RecipeNeed struct {
	Recipe string
	// TakeOver says the tool is there without qhost.
	TakeOver bool
	// Open says why there is no step; Step is empty then.
	Open string
	Step Step
}

// RecipePlanner returns the needs of the wanted recipes in the order they have to run. A recipe that qhost leads has
// none, and recipes that are not wanted are never named: the list means at least these.
type RecipePlanner func(names []string) ([]RecipeNeed, error)

// Read returns the RecipePlanner of the host.
func (recipesBlock) Read(ctx context.Context, e Env) (any, error) {
	if e.Recipes == nil {
		return nil, errors.New("no access to the recipes")
	}
	return e.Recipes(ctx)
}

func recipeNeeds(want *yaml.Node, have any) ([]RecipeNeed, error) {
	var names []string
	plan, ok := have.(RecipePlanner)
	if !ok {
		return nil, errors.New("no access to the recipes")
	}
	if err := want.Decode(&names); err != nil {
		return nil, err
	}
	return plan(names)
}

// Compare names each wanted recipe that qhost does not lead.
func (recipesBlock) Compare(want *yaml.Node, have any) []string {
	needs, err := recipeNeeds(want, have)
	if err != nil {
		return []string{err.Error()}
	}
	var out []string
	for _, n := range needs {
		switch {
		case n.Open != "":
			// "; " separates the differences.
			out = append(out, RecipeByHand+n.Recipe+" ("+strings.ReplaceAll(n.Open, "; ", ", ")+")")
		case n.TakeOver:
			out = append(out, RecipeForeign+n.Recipe)
		default:
			out = append(out, RecipeMissing+n.Recipe)
		}
	}
	return out
}

// Plan installs or takes over each recipe that has a step.
func (recipesBlock) Plan(_ context.Context, _ Env, want *yaml.Node, have any) ([]Step, error) {
	needs, err := recipeNeeds(want, have)
	if err != nil {
		return nil, err
	}
	var steps []Step
	for _, n := range needs {
		if n.Open == "" {
			steps = append(steps, n.Step)
		}
	}
	return steps, nil
}
