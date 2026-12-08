package recipes

import "github.com/castrowithcee/qatlas-host/internal/software/recipe"

// tool returns a recipe that only installs one package of the same name.
func tool(name string, title, summary recipe.Text) recipe.Recipe {
	return recipe.Recipe{
		Name:     name,
		Title:    title,
		Summary:  summary,
		Backends: []string{"apt"}, // RHEL family: EPEL only
		Steps:    []recipe.Step{recipe.Package{Names: []string{name}}},
	}
}

// FZF installs the fuzzy finder fzf.
func FZF() recipe.Recipe {
	return tool("fzf",
		recipe.Text{EN: "fzf", DE: "fzf"},
		recipe.Text{
			EN: "Installs fzf, a fuzzy finder: type a few letters to search files, command history and lists, and pick a match.",
			DE: "Installiert fzf, einen Fuzzy-Finder: Mit ein paar Buchstaben Dateien, Befehlsverlauf und Listen durchsuchen und einen Treffer wählen.",
		})
}

// MC installs the file manager Midnight Commander.
func MC() recipe.Recipe {
	return tool("mc",
		recipe.Text{EN: "Midnight Commander", DE: "Midnight Commander"},
		recipe.Text{
			EN: "Installs Midnight Commander (mc), a two-pane file manager for the terminal with a built-in viewer and editor.",
			DE: "Installiert Midnight Commander (mc), einen Dateimanager mit zwei Spalten für das Terminal, mit eingebautem Betrachter und Editor.",
		})
}

// Micro installs the text editor micro.
func Micro() recipe.Recipe {
	return tool("micro",
		recipe.Text{EN: "micro", DE: "micro"},
		recipe.Text{
			EN: "Installs micro, a simple terminal text editor that uses the usual shortcuts (Ctrl+S to save, Ctrl+Q to quit).",
			DE: "Installiert micro, einen einfachen Texteditor für das Terminal mit den gewohnten Tastenkürzeln (Strg+S speichern, Strg+Q beenden).",
		})
}
