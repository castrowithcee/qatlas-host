package profilehost

import (
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// exportListed is the limit of a list of names in the format.
const exportListed = 32

func (x *exporter) updates(ctx context.Context) {
	a, err := pkgmgr.ReadAuto(ctx, x.s.Pkg())
	switch {
	case err != nil:
		x.comment("The automatic updates are not part of it: they could not be read.")
	case !a.Supported:
		x.comment("The automatic updates are not part of it: qhost knows none for this system.")
	default:
		x.doc.Updates = &exportUpdates{Automatic: a.Active}
	}
}

// recipes names the recipes that qhost leads.
func (x *exporter) recipes(ctx context.Context) {
	read := x.s.Recipes
	if read == nil {
		read = recipe.ReadState
	}
	st, err := read()
	var found map[string]recipe.Detection
	env := x.s.Pkg()
	if err == nil {
		found, err = firstsetup.DetectRecipes(ctx, env, st)
	}
	if err != nil {
		x.comment("The recipes are not part of it: they could not be read.")
		return
	}
	reg := recipes.Default().For(pkgmgr.BackendName(env))
	led, foreign, gone, settings := recipesByState(reg, found)
	unknown := 0
	for name := range st.Recipes {
		if _, ok := reg.Get(name); !ok {
			unknown++
		}
	}
	for _, list := range [][]string{led, foreign, gone, settings} {
		slices.Sort(list)
	}
	x.named("The settings and secrets of these recipes are not part of it: %s.", settings)
	x.named("Tools that are there without qhost leading them are not part of it: %s.", foreign)
	x.named("Recipes that qhost led and whose packages are gone are not part of it: %s.", gone)
	if unknown > 0 {
		x.comment("Recipes that this version of qhost does not know and that are not part of it: %d.", unknown)
	}
	if len(led) > exportListed {
		x.named("Recipes beyond what a profile holds: %s.", led[exportListed:])
		led = led[:exportListed]
	}
	x.doc.Recipes = led
}

// recipesByState sorts the recipes into those qhost leads, those that are there without it, those whose packages are
// gone and, among the led ones, those with settings or secrets.
func recipesByState(reg *recipe.Registry, found map[string]recipe.Detection) (led, foreign, gone, settings []string) {
	for _, name := range reg.Names() {
		d := found[name]
		rec, _ := reg.Get(name)
		switch {
		case d.Status == recipe.Foreign:
			foreign = append(foreign, name)
		case d.Entry != nil && d.Stale:
			gone = append(gone, name)
		case d.Entry != nil:
			led = append(led, name)
			if len(d.Entry.Settings) > 0 || slices.ContainsFunc(rec.Settings, recipe.Setting.Secret) {
				settings = append(settings, name)
			}
		}
	}
	return led, foreign, gone, settings
}

func (x *exporter) named(format string, names []string) {
	if len(names) > 0 {
		x.comment(format, strings.Join(names, ", "))
	}
}

// areas names the purpose areas that a profile can hold and that are on, as the interface shows them.
func (x *exporter) areas() {
	choices, err := areas.Read(x.s.Areas.File)
	if err != nil {
		x.comment("The purpose areas are not part of it: they could not be read.")
		return
	}
	on, chosen := choices[areas.Deploy]
	if on || !chosen && x.s.Areas.Present != nil && x.s.Areas.Present() {
		x.doc.Areas = []string{areas.Deploy}
	}
	if choices[areas.Control] {
		x.comment("The purpose area control is not part of it.")
	}
}
