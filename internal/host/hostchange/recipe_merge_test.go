package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// mergeWorld is a recipeWorld whose recipe has a Merge step and a foreign build of the tool.
func mergeWorld(t *testing.T) *recipeWorld {
	t.Helper()
	w := newRecipeWorld(t)
	rec := recipe.Recipe{
		Name: "merge-tool", Title: recipe.Text{EN: "Merge tool", DE: "Merge-Werkzeug"}, Summary: recipe.Text{EN: "A.", DE: "A."},
		Others: [][]string{{"merge-tool-distro"}},
		Steps: []recipe.Step{
			recipe.Package{Names: []string{"merge-tool"}},
			recipe.Merge{Path: w.root + "/etc/merge.json", Template: "merge.tmpl"},
		},
		Templates: fstest.MapFS{"merge.tmpl": {Data: []byte("{\"live-restore\": true}\n")}},
	}
	reg, err := recipe.NewRegistry(rec)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: w.env, Services: hostservices.Reader{Exec: w.sd.show}, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	w.runner.Registry = r
	return w
}

func TestTakeOverMergesTheSettingsAndTheUndoPutsTheFileBack(t *testing.T) {
	w := mergeWorld(t)
	w.installed["merge-tool-distro"] = "1.0"
	path := filepath.Join(w.root, "etc/merge.json")
	own := "{\n  \"data-root\": \"/data\"\n}\n"
	if err := os.WriteFile(path, []byte(own), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply(ActionRecipeInstall, "merge-tool"); err == nil || !strings.Contains(err.Error(), "take it over") {
		t.Fatalf("install over the foreign build: %v", err)
	}
	res := w.mustApply(ActionRecipeTakeOver, "merge-tool")
	if got := w.file("etc/merge.json"); got != "{\n  \"data-root\": \"/data\",\n  \"live-restore\": true\n}\n" {
		t.Fatalf("merged file %q", got)
	}
	for _, c := range w.calls {
		if !strings.HasPrefix(c, "[builtin]") {
			t.Fatalf("take over ran %q", c)
		}
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.file("etc/merge.json"); got != own {
		t.Fatalf("undo left %q", got)
	}
}

func TestTakeOverRefusesIptablesOffAndLeavesTheFileAlone(t *testing.T) {
	w := mergeWorld(t)
	w.installed["merge-tool-distro"] = "1.0"
	bad := "{\"iptables\": false}\n"
	if err := os.WriteFile(filepath.Join(w.root, "etc/merge.json"), []byte(bad), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply(ActionRecipeTakeOver, "merge-tool"); err == nil || !strings.Contains(err.Error(), "iptables") {
		t.Fatalf("iptables false was accepted: %v", err)
	}
	if w.file("etc/merge.json") != bad {
		t.Fatal("the file changed")
	}
	if _, ok := w.state().Recipes["merge-tool"]; ok {
		t.Fatal("the recipe was recorded")
	}
}

func TestTakeOverCreatesAMissingFileAndSkipsAMissingFolderAndKeepsAFinishedFile(t *testing.T) {
	w := mergeWorld(t)
	w.installed["merge-tool-distro"] = "1.0"
	res := w.mustApply(ActionRecipeTakeOver, "merge-tool")
	if w.file("etc/merge.json") != "{\n  \"live-restore\": true\n}\n" {
		t.Fatalf("new file %q", w.file("etc/merge.json"))
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil || w.file("etc/merge.json") != "" {
		t.Fatalf("undo: %v %q", err, w.file("etc/merge.json"))
	}
	// already holding the setting: no write, the odd formatting stays
	odd := "{ \"live-restore\":true }"
	if err := os.WriteFile(filepath.Join(w.root, "etc/merge.json"), []byte(odd), 0o640); err != nil {
		t.Fatal(err)
	}
	w.mustApply(ActionRecipeTakeOver, "merge-tool")
	if w.file("etc/merge.json") != odd {
		t.Fatalf("file reformatted: %q", w.file("etc/merge.json"))
	}
	// a missing folder is no failure and writes nothing
	w.mustApply(ActionRecipeRemove, "merge-tool")
	if err := os.RemoveAll(filepath.Join(w.root, "etc")); err != nil {
		t.Fatal(err)
	}
	res = w.mustApply(ActionRecipeTakeOver, "merge-tool")
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
}
