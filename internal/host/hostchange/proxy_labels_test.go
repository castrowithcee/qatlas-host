package hostchange

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

const traefikRoute = traefikDir + "dynamic/qhost-app.example.org.yml"

func (w *recipeWorld) traefikFiles() string {
	w.t.Helper()
	return w.file(traefikDir+"compose.yaml") + w.file(traefikDir+"traefik.yml") + w.file(traefikRoute)
}

// newOlderProxyWorld has a Traefik with a route from a release before the setting.
func newOlderProxyWorld(t *testing.T) (*recipeWorld, *fakeStacks) {
	t.Helper()
	w, f, _ := newSwitchWorld(t)
	w.mustApply(ActionRecipeConfigure, recipe.TraefikRecipeName, recipe.StackLabels+"=off")
	st := w.state()
	delete(st.Recipes[recipe.TraefikRecipeName].Settings, recipe.StackLabels)
	raw, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	w.write("qhost-etc/recipes.json", string(raw))
	return w, f
}

func TestAnOlderProxyReadsLabelsOnlyWhenAnAdministratorTurnsThemOn(t *testing.T) {
	w, f := newOlderProxyWorld(t)
	before := w.traefikFiles()
	if strings.Contains(before, "docker:") || strings.Contains(before, "priority") {
		t.Fatalf("the older proxy reads labels:\n%s", before)
	}
	w.mustApply(ActionRouteSync)
	w.mustApply(ActionRecipeConfigure, recipe.TraefikRecipeName)
	if got := w.traefikFiles(); got != before {
		t.Errorf("a setup that does not name the setting changes the files:\n%s", got)
	}

	res := w.mustApply(ActionRecipeConfigure, recipe.TraefikRecipeName, recipe.StackLabels+"=on")
	got := w.traefikFiles()
	if !strings.Contains(got, "exposedByDefault: false") || !strings.Contains(got, "priority: 22") {
		t.Errorf("the labels are not on:\n%s", got)
	}
	if last := f.commits[len(f.commits)-1]; !slices.Contains(last, "traefik/traefik.yml") || !slices.Contains(last, "traefik/dynamic/qhost-app.example.org.yml") {
		t.Errorf("not committed together: %v", last)
	}
	w.undo(res.Entry.ID)
	if back := w.traefikFiles(); back != before {
		t.Errorf("the undo leaves other files:\n%s", back)
	}
	w.mustApply(ActionRecipeConfigure, recipe.TraefikRecipeName, recipe.StackLabels+"=on")
	w.mustApply(ActionRecipeConfigure, recipe.TraefikRecipeName)
	if w.traefikFiles() != got {
		t.Error("a setup that does not name the setting turns it off")
	}
}

func TestASwitchToTraefikReadsLabelsAndSaysSo(t *testing.T) {
	w, _ := newOlderProxyWorld(t)
	w.mustApply(ActionProxySwitch, recipe.CaddyRecipeName)
	plan, err := w.runner.Registry.Preview(ActionProxySwitch, []string{recipe.TraefikRecipeName})
	if err != nil || !strings.Contains(plan.Sentence, "reads the labels of the stacks") {
		t.Errorf("%v %s", err, plan.Sentence)
	}
	w.mustApply(ActionProxySwitch, recipe.TraefikRecipeName)
	if !strings.Contains(w.traefikFiles(), "priority: 22") {
		t.Errorf("a new Traefik does not read labels:\n%s", w.traefikFiles())
	}
}

func TestARestoredRecipeKeepsLabelsOffWhereTheOldHostHadNone(t *testing.T) {
	for stored, want := range map[string]string{"": "stack-labels=off", "on": "stack-labels=on"} {
		settings := map[string]string{}
		if stored != "" {
			settings[recipe.StackLabels] = stored
		}
		got, reason := oldSettings(recipes.TraefikRecipe(), recipe.Entry{Settings: settings})
		if reason != "" || !slices.Contains(got, want) {
			t.Errorf("%q: %v %s", stored, got, reason)
		}
	}
}

func TestUndoOfTheLabelsKeepsAChangeByHandUncommittedAndWritesTheRoutesBack(t *testing.T) {
	w, f := newOlderProxyWorld(t)
	w.mustApply(ActionRouteSync)
	was := maps.Clone(f.committed)
	w.write(traefikDir+"compose.yaml", w.file(traefikDir+"compose.yaml")+"# by hand\n")
	before := w.traefikFiles()
	on := recipe.StackLabels + "=on"
	shown := w.refused(ActionRecipeConfigure, recipe.TraefikRecipeName, on)
	res := w.mustApply(ActionRecipeConfigure, recipe.TraefikRecipeName, on, shown[0].Option())
	w.undo(res.Entry.ID)
	if back := w.traefikFiles(); back != before || !maps.Equal(f.committed, was) {
		t.Errorf("files:\n%s\ncommitted %v, want %v", back, f.committed, was)
	}
}

func TestLabelsAreNotTurnedOnOverAnUncommittedRoute(t *testing.T) {
	w, _ := newOlderProxyWorld(t)
	w.mustApply(ActionRouteSync)
	w.write(traefikRoute, w.file(traefikRoute)+"# by hand\n")
	before := w.traefikFiles()
	got := w.refused(ActionRecipeConfigure, recipe.TraefikRecipeName, recipe.StackLabels+"=on")
	if len(got) != 1 || !got[0].Uncommitted || w.traefikFiles() != before {
		t.Errorf("%+v", got)
	}
}
