package hostrestore

import (
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The kinds of the entries of the package step.
const (
	KindSource  = "source"
	KindPackage = "package"
)

// CheckSources says what a restore does with files of package sources of the snapshot, as
// hostchange.CheckRestoreSources does.
type CheckSources func(ctx context.Context, files []string) ([]hostchange.SourceCheck, error)

// Packages are the entries of the package step: the foreign package sources of the old server and the packages a
// person chose there, in that order.
func Packages(ctx context.Context, old hostdescription.Description, env pkgmgr.Env, check CheckSources) ([]Entry, error) {
	backend := pkgmgr.BackendName(env)
	if backend == "" {
		return nil, pkgmgr.ErrUnsupported
	}
	wrong := ""
	if old.Software.PackageManager != backend {
		wrong = "the old server manages its packages with " + backupcompare.Mask(old.Software.PackageManager) + ", this one with " + backend
	}
	sources, err := sourceEntries(ctx, old, env, check, wrong)
	if err != nil {
		return nil, err
	}
	packages, err := packageEntries(ctx, old, env, backend, wrong)
	return append(sources, packages...), err
}

// otherRelease is why the sources of the old server do not fit this one by default, empty when they do.
func otherRelease(old hostdescription.Description, env pkgmgr.Env) string {
	id, version := pkgmgr.Release(env.FS)
	d := old.System.Distribution
	if d == nil {
		return "the description does not say which distribution the source is for"
	}
	if was := pkgmgr.ReleaseOf(d.ID, d.Version); d.ID != id || was != version {
		return "the source is for " + backupcompare.Mask(d.ID+" "+was) + ", this server runs " + id + " " + version
	}
	return ""
}

func sourceEntries(ctx context.Context, old hostdescription.Description, env pkgmgr.Env, check CheckSources, wrong string) ([]Entry, error) {
	var files []string
	for _, s := range old.Software.Sources {
		if !slices.Contains(files, s.File) {
			files = append(files, s.File)
		}
	}
	if wrong != "" {
		var out []Entry
		for _, f := range files {
			name := backupcompare.Mask(f)
			out = append(out, Entry{ID: hostchange.RestoreSourcePrefix + name, Kind: KindSource, Name: name, State: Unusable, Reason: wrong})
		}
		return out, nil
	}
	if len(files) == 0 {
		return nil, nil
	}
	checks, err := check(ctx, files)
	if err != nil {
		return nil, err
	}
	release := otherRelease(old, env)
	var out []Entry
	for _, c := range checks {
		name := backupcompare.Mask(c.File)
		e := Entry{ID: hostchange.RestoreSourcePrefix + name, Kind: KindSource, Name: name, Detail: strings.Join(c.Hosts, " "), State: New, Selected: release == "", Reason: release}
		switch c.Status {
		case hostchange.RestorePresent:
			e.State, e.Selected, e.Reason = Present, false, c.Reason
		case hostchange.RestoreSkipped:
			e.State, e.Selected, e.Reason = Unusable, false, c.Reason
		}
		out = append(out, e)
	}
	return out, nil
}

func packageEntries(ctx context.Context, old hostdescription.Description, env pkgmgr.Env, backend, wrong string) ([]Entry, error) {
	valid := func(n string) bool {
		return pkgmgr.ValidRestoreName(n) && pkgmgr.Detect(env).PackageName().MatchString(n)
	}
	var names []string
	for _, n := range old.Software.Packages {
		if valid(n) && wrong == "" {
			names = append(names, n)
		}
	}
	installed := map[string]string{}
	if len(names) > 0 {
		var err error
		if installed, err = pkgmgr.Installed(ctx, env, names); err != nil {
			return nil, err
		}
	}
	recipeOf := recipePackages(old, backend)
	var out []Entry
	seen := map[string]bool{}
	for _, n := range old.Software.Packages {
		name := backupcompare.Mask(n)
		if seen[name] {
			continue
		}
		seen[name] = true
		e := Entry{ID: hostchange.RestorePackagePrefix + name, Kind: KindPackage, Name: name, State: New, Selected: true}
		_, here := installed[n]
		switch {
		case wrong != "":
			e.State, e.Selected, e.Reason = Unusable, false, wrong
		case !valid(n):
			e.State, e.Selected, e.Reason = Unusable, false, "it is no package name"
		case here:
			e.State, e.Selected = Present, false
		case pkgmgr.SystemPackage(backend, n):
			e.State, e.Selected, e.Reason = Unusable, false, "kernel, drivers, boot loader and packages of the provider belong to this server"
		case recipeOf[n] != "":
			e.Selected, e.Reason = false, "the recipe "+recipeOf[n]+" brings it"
		}
		out = append(out, e)
	}
	return out, nil
}

// recipePackages maps each package of a recipe that qhost led on the old server to the name of the recipe.
func recipePackages(old hostdescription.Description, backend string) map[string]string {
	out := map[string]string{}
	registry := recipes.Default().For(backend)
	for _, r := range old.Software.Recipes {
		if r.Status != string(recipe.Installed) && r.Status != string(recipe.TakenOver) {
			continue
		}
		if def, ok := registry.Get(r.Name); ok {
			for _, p := range def.Packages() {
				out[p] = def.Name
			}
		}
	}
	return out
}
