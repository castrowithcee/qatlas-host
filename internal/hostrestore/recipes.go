package hostrestore

import (
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The kinds of the entries of the recipe step.
const (
	KindRecipe       = "recipe"
	KindDockerConfig = "docker-config"
)

// CheckRecipes says what a restore does with the recipes of a snapshot, as hostchange.CheckRestoreRecipes does.
type CheckRecipes func(ctx context.Context) (hostchange.RecipeChecks, error)

// Recipes are the entries of the recipe step: the recipes qhost led on the old server, Docker first, followed by its
// daemon.json.
func Recipes(ctx context.Context, old hostdescription.Description, check CheckRecipes) ([]Entry, error) {
	found, err := check(ctx)
	if err != nil {
		return nil, err
	}
	var led []string
	for _, r := range old.Software.Recipes {
		if r.Status == string(recipe.Installed) || r.Status == string(recipe.TakenOver) {
			led = append(led, r.Name)
		}
	}
	var out []Entry
	docker := 0
	for _, c := range found.Recipes {
		e := stepEntry(hostchange.RestoreRecipePrefix+backupcompare.Mask(c.Name), KindRecipe, c.Name, c.Status, c.Reason)
		var settings []string
		for _, s := range c.Settings {
			settings = append(settings, backupcompare.Mask(s))
		}
		e.Detail = strings.Join(settings, " ")
		if e.State == New && !slices.Contains(led, c.Name) {
			e.State, e.Selected, e.Reason = Unusable, false, "it was not installed on the old server any more"
		}
		out = append(out, e)
		if c.Name == "docker" {
			docker = len(out)
		}
	}
	out = append(out, unlisted(led, found)...)
	if found.Docker != nil {
		out = slices.Insert(out, docker, dockerEntry(*found.Docker))
	}
	return out, nil
}

// unlisted are the recipes of the old server without settings in the snapshot.
func unlisted(led []string, found hostchange.RecipeChecks) []Entry {
	reason := found.Problem
	if reason == "" {
		reason = "the snapshot holds no settings of it"
	}
	var out []Entry
	for _, n := range led {
		if !slices.ContainsFunc(found.Recipes, func(c hostchange.RecipeCheck) bool { return c.Name == n }) {
			name := backupcompare.Mask(n)
			out = append(out, Entry{ID: hostchange.RestoreRecipePrefix + name, Kind: KindRecipe, Name: name, State: Unusable,
				Reason: reason + ": run 'sudo qhost software install " + name + "'"})
		}
	}
	return out
}

func dockerEntry(d hostchange.DockerConfigCheck) Entry {
	e := stepEntry(hostchange.RestoreDockerConfig, KindDockerConfig, "daemon.json", d.Status, d.Reason)
	var detail []string
	if d.DataRoot != "" {
		detail = append(detail, "data-root "+backupcompare.Mask(d.DataRoot)+" (images, containers and volumes move there)")
	}
	if len(d.Keys) > 0 {
		detail = append(detail, "sets "+backupcompare.Mask(strings.Join(d.Keys, ", ")))
	}
	e.Detail = strings.Join(detail, "; ")
	return e
}

// stepEntry is an entry from a check whose empty status says that it is to be taken over.
func stepEntry(id, kind, name, status, reason string) Entry {
	e := Entry{ID: id, Kind: kind, Name: backupcompare.Mask(name), State: New, Selected: true, Reason: reason}
	switch status {
	case hostchange.RestorePresent:
		e.State, e.Selected = Present, false
	case hostchange.RestoreSkipped:
		e.State, e.Selected = Unusable, false
	}
	return e
}
