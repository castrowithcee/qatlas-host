package tui

import (
	"cmp"
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// withRecipesOver asks to install the recipes. ask gets the lines that name the limits their new stacks go over; none
// where no recipe brings one. The stack of a container recipe comes to the service of the system engine.
func (m *Model) withRecipesOver(recs []recipe.Recipe, ask func(over []kittui.DialogLine) tea.Cmd) tea.Cmd {
	adding := 0
	if m.deploy == nil || m.deploy.Installed() {
		for _, rec := range recs {
			// A stack that was removed before is remembered and is no new one.
			known := slices.ContainsFunc(m.snap.status.Engine.Stacks, func(s control.StackStatus) bool {
				return s.Name == rec.Name && cmp.Or(s.Engine, control.EngineSystem) == control.EngineSystem
			})
			if _, container := rec.Stack(); container && !known {
				adding++
			}
		}
	}
	return m.withOver("", adding, func(note string) tea.Cmd {
		if note == "" {
			return ask(nil)
		}
		return ask([]kittui.DialogLine{{Text: note, Style: kittui.StyleWarn}})
	})
}
