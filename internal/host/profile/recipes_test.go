package profile

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestWantedRecipesAreComparedAndOnlyThoseWithAStepArePlanned(t *testing.T) {
	step := func(name string) Step { return Step{Action: "demo.fix", Args: []string{name}} }
	needs := []RecipeNeed{{Recipe: "docker", Step: step("docker")}, {Recipe: "tmux", TakeOver: true, Step: step("tmux")},
		{Recipe: "traefik", Open: "a setting is missing; answer it"}}
	var asked []string
	e := Env{Recipes: func(context.Context) (RecipePlanner, error) {
		return func(names []string) ([]RecipeNeed, error) { asked = names; return needs, nil }, nil
	}}
	eff, err := Merge(map[Layer][]byte{LayerBase: []byte("format: 1\nrecipes: [docker, tmux, traefik]\n")})
	if err != nil {
		t.Fatal(err)
	}
	d := CompareWanted(context.Background(), eff, e)
	want := RecipeMissing + "docker; " + RecipeForeign + "tmux; " + RecipeByHand + "traefik (a setting is missing, answer it)"
	if len(d) != 1 || d[0].Status != StatusDiffers || d[0].Message != want || len(d[0].Steps) != 2 ||
		!slices.Equal(d[0].Steps[1].Args, []string{"tmux"}) || len(asked) != 3 {
		t.Fatalf("%+v, asked %q", d, asked)
	}
	needs = nil
	if d = CompareWanted(context.Background(), eff, e); d[0].Status != StatusFits || len(d[0].Steps) != 0 {
		t.Fatalf("a host that has them: %+v", d)
	}
	e.Recipes = func(context.Context) (RecipePlanner, error) { return nil, errors.New("demo failure") }
	if d = CompareWanted(context.Background(), eff, e); d[0].Status != StatusUnread {
		t.Fatalf("unreadable recipes: %+v", d)
	}
}
