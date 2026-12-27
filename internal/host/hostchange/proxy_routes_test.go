package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const traefikDir = "srv/stacks/traefik/"

// routeFilesOf lists what lies in the folder of a proxy for the routes: the files of the routes and the join.
func (w *recipeWorld) routeFilesOf(p proxy) []string {
	w.t.Helper()
	dir := "srv/stacks/" + p.recipe + "/"
	var out []string
	entries, _ := os.ReadDir(filepath.Join(w.root, dir, p.dir))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	if w.file(dir+"compose.override.yaml") != "" {
		out = append(out, "compose.override.yaml")
	}
	return out
}

func (w *recipeWorld) wantRouteFiles(when string, p proxy, want ...string) {
	w.t.Helper()
	if got := w.routeFilesOf(p); !slices.Equal(got, want) {
		w.t.Errorf("%s: files of the routes of %s %v, want %v", when, p.title, got, want)
	}
}

// changeRoutes takes the route of the world away and adds one to another stack.
func (w *recipeWorld) changeRoutes() {
	w.t.Helper()
	w.mustApply(ActionRouteRemove, "app.example.org")
	w.mustApply(ActionRouteAdd, "new.example.org", "acme", "stack", "blog", "web", "8080")
}

func (w *recipeWorld) undo(id string) {
	w.t.Helper()
	if res, err := w.runner.Undo(context.Background(), id); err != nil || res.Entry.Result != ResultApplied {
		w.t.Fatalf("undo: %v %+v", err, res.Entry)
	}
}

func TestProxyThatComesBackHasTheRoutesOfTheListAsItIsThen(t *testing.T) {
	newOnes := func(p proxy) []string {
		return []string{"qhost-new.example.org" + p.format.Suffix, "compose.override.yaml"}
	}
	t.Run("switch and back", func(t *testing.T) {
		w, _, _ := newSwitchWorld(t)
		w.mustApply(ActionProxySwitch, recipe.CaddyRecipeName)
		w.wantRouteFiles("after the switch", traefikProxy)
		w.changeRoutes()
		w.mustApply(ActionProxySwitch, recipe.TraefikRecipeName)
		w.wantRouteFiles("after the switch back", traefikProxy, newOnes(traefikProxy)...)
		w.wantRouteFiles("after the switch back", caddyProxy)
		if strings.Contains(w.file(traefikDir+"compose.override.yaml"), "shop") {
			t.Error("the proxy still joins the network of the route that went")
		}
	})
	t.Run("undo of a switch", func(t *testing.T) {
		w, _, _ := newSwitchWorld(t)
		res := w.mustApply(ActionProxySwitch, recipe.CaddyRecipeName)
		w.changeRoutes()
		w.undo(res.Entry.ID)
		w.wantRouteFiles("after the undo", traefikProxy, newOnes(traefikProxy)...)
		w.wantRouteFiles("after the undo", caddyProxy)
	})
	t.Run("remove, then install each", func(t *testing.T) {
		for _, p := range proxies {
			w, _, _ := newSwitchWorld(t)
			w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
			w.wantRouteFiles("after the removal", traefikProxy)
			w.changeRoutes()
			w.mustApply(ActionRecipeInstall, p.recipe)
			w.wantRouteFiles("after the install", p, newOnes(p)...)
		}
	})
	t.Run("undo of a removal and of an install", func(t *testing.T) {
		w, _, _ := newSwitchWorld(t)
		res := w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
		w.changeRoutes()
		w.undo(res.Entry.ID)
		w.wantRouteFiles("after the undo of the removal", traefikProxy, newOnes(traefikProxy)...)
		w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
		res = w.mustApply(ActionRecipeInstall, recipe.CaddyRecipeName)
		w.undo(res.Entry.ID)
		w.wantRouteFiles("after the undo of the install", caddyProxy)
	})
}

// The files of the routes go and come in the commit of the files of the stack.
func TestProxyRoutesAreCommittedWithTheStack(t *testing.T) {
	w, f, _ := newSwitchWorld(t)
	commits := len(f.commits)
	w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
	w.mustApply(ActionRecipeInstall, recipe.TraefikRecipeName)
	if got := f.commits[commits:]; len(got) != 2 {
		t.Fatalf("commits %v, want one for each change", got)
	}
	for _, c := range f.commits[commits:] {
		for _, file := range []string{"traefik/compose.yaml", "traefik/compose.override.yaml", "traefik/dynamic/qhost-app.example.org.yml"} {
			if !slices.Contains(c, file) {
				t.Errorf("the commit %v lacks %s", c, file)
			}
		}
	}
	if left, err := f.Changed(context.Background(), "", []string{"traefik/compose.override.yaml", "traefik/dynamic/qhost-app.example.org.yml"}); err != nil || len(left) != 0 {
		t.Errorf("not committed: %v %v", left, err)
	}
}

func TestRemovedProxyKeepsTheFilesOfTheUserAndThePreviewNamesChangedOnes(t *testing.T) {
	w, f, _ := newSwitchWorld(t)
	preview := func() string {
		t.Helper()
		plan, err := w.runner.Registry.Preview(ActionRecipeRemove, []string{recipe.TraefikRecipeName})
		if err != nil {
			t.Fatal(err)
		}
		return plan.Sentence
	}
	if s := preview(); strings.Contains(s, "changed by hand") {
		t.Errorf("the preview names a change nobody made: %q", s)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(w.root, traefikDir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("dynamic/own.yml", "mine\n")
	write("secrets.env", "TOKEN=x\n")
	write("dynamic/qhost-app.example.org.yml", w.file(traefikDir+"dynamic/qhost-app.example.org.yml")+"# by hand\n")
	if err := f.Commit(context.Background(), "", []string{"traefik/dynamic/own.yml", "traefik/secrets.env", "traefik/dynamic/qhost-app.example.org.yml"}, false); err != nil {
		t.Fatal(err)
	}
	if s := preview(); !strings.Contains(s, "and that difference is lost: dynamic/qhost-app.example.org.yml.") {
		t.Errorf("the preview does not name the changed file: %q", s)
	}
	w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
	w.wantRouteFiles("after the removal", traefikProxy, "own.yml")
	if w.file(traefikDir+"dynamic/own.yml") != "mine\n" || w.file(traefikDir+"secrets.env") != "TOKEN=x\n" {
		t.Error("a file of the user changed")
	}
}

// A host where an earlier version left the files of a removed proxy gets them right with the next install.
func TestInstallProxyTakesLeftoversOfAnEarlierVersionAway(t *testing.T) {
	w, _, _ := newSwitchWorld(t)
	old := w.file(traefikDir + "dynamic/qhost-app.example.org.yml")
	w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
	w.changeRoutes()
	dir := filepath.Join(w.root, traefikDir, "dynamic")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "qhost-app.example.org.yml"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	w.mustApply(ActionRecipeInstall, recipe.TraefikRecipeName)
	w.wantRouteFiles("after the install", traefikProxy, "qhost-new.example.org.yml", "compose.override.yaml")
}

// Nobody read which files an order of a control station would replace.
func TestAnOrderOfAControlStationKeepsAChangedFileOfARoute(t *testing.T) {
	w, _, _ := newSwitchWorld(t)
	name := filepath.Join(w.root, traefikDir, "dynamic", "qhost-app.example.org.yml")
	ours := w.file(traefikDir + "dynamic/qhost-app.example.org.yml")
	w.mustApply(ActionRecipeRemove, recipe.TraefikRecipeName)
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(ours+"# by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.runner.Station = "desk"
	_, err := w.runner.Apply(context.Background(), ActionRecipeInstall, []string{recipe.TraefikRecipeName}, nil)
	if ref, ok := isRefusal(err); !ok || len(ref.Changed) != 1 || !strings.HasSuffix(ref.Changed[0].Path, "dynamic/qhost-app.example.org.yml") {
		t.Fatalf("error %v", err)
	}
	if got, _ := os.ReadFile(name); string(got) != ours+"# by hand\n" {
		t.Errorf("the file is now %q", got)
	}
	if err := os.WriteFile(name, []byte(ours), 0o644); err != nil {
		t.Fatal(err)
	}
	w.mustApply(ActionRecipeInstall, recipe.TraefikRecipeName)
}
