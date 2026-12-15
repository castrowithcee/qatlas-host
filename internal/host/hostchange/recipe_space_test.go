package hostchange

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func TestRecipeRefusesDataThatDoesNotFitOnTheDisk(t *testing.T) {
	var asked string
	free := int64(19 << 20)
	old := freeBytes
	t.Cleanup(func() { freeBytes = old })
	freeBytes = func(dir string) (int64, error) { asked = dir; return free, nil }
	w := newRecipeWorld(t, func(r *recipe.Recipe) {
		text := recipe.Text{EN: "Memory", DE: "Gedächtnis"}
		r.Settings = append(r.Settings, recipe.Setting{Key: "memory", Kind: tui.FieldText, Default: "10d", Label: text, Help: text})
		r.Steps = append([]recipe.Step{recipe.Space{Dir: "/var/lib/demo", Setting: "memory", BytesPerDay: 1 << 20}}, r.Steps...)
	})
	if _, err := w.apply(ActionRecipeInstall, "demo-tool"); err == nil || !strings.Contains(err.Error(), "more than half of the 19 MB free") {
		t.Fatalf("%v", err)
	}
	if len(w.calls) != 0 || asked != "/var/lib/demo" {
		t.Errorf("the refused change ran %v, asked %q", w.calls, asked)
	}
	free = 20 << 20
	if _, err := w.apply(ActionRecipeInstall, "demo-tool"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.apply(ActionRecipeConfigure, "demo-tool", "memory=11d"); err == nil || !strings.Contains(err.Error(), "memory=11d") {
		t.Errorf("configure: %v", err)
	}
}

func TestFreeBytesReadsTheNearestFolder(t *testing.T) {
	if n, err := freeBytes(t.TempDir() + "/not/there"); err != nil || n <= 0 {
		t.Errorf("%d %v", n, err)
	}
}
