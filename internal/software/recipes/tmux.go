package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// TmuxRecipe installs tmux. Its configuration is not a setting: the content of ~/.tmux.conf is free text that a
// person imports with the action recipe.tmux-config, so it never passes through the settings of a recipe.
func TmuxRecipe() recipe.Recipe {
	return recipe.Recipe{
		Name:  "tmux",
		Title: recipe.Text{EN: "tmux", DE: "tmux"},
		Summary: recipe.Text{
			EN: "Installs tmux, the terminal multiplexer that keeps sessions running when you disconnect.",
			DE: "Installiert tmux, den Terminal-Multiplexer, der Sitzungen beim Trennen weiterlaufen lässt.",
		},
		Steps: []recipe.Step{recipe.Package{Names: []string{"tmux"}}},
	}
}

// TmuxBaseConfig is the base configuration that can be written instead of an imported one.
func TmuxBaseConfig() []byte {
	b, err := templates.ReadFile("templates/tmux.conf")
	if err != nil {
		panic(err)
	}
	return b
}
