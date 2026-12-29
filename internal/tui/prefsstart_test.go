package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// A start area stored under the names of the ungrouped navigation loads without a warning, on the area that holds it
// now, and the file is not touched.
func TestStoredStartAreasLoadOnTheirNewArea(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	for old, want := range map[string]string{
		"stacks": "deployment", "runs": "deployment", "containers": "deployment", "proposals": "deployment",
		"system": "host", "settings": "platform", "overview": "overview", "host": "host", "deployment": "deployment",
		"platform": "platform",
	} {
		path := filepath.Join(t.TempDir(), "tui.yaml")
		raw := "start: " + old + "\nnavigation: tabs\n"
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		got, warnings := uiprefs.Load(path, schema)
		if len(warnings) != 0 || got.Start != want || got.Navigation != uiprefs.NavigationSidebar {
			t.Errorf("start %q: got %q, navigation %q, warnings %v, want %q", old, got.Start, got.Navigation, warnings, want)
		}
		if after, _ := os.ReadFile(path); string(after) != raw {
			t.Errorf("start %q: the file was rewritten", old)
		}
	}
}

// The choice of the start area in General offers the areas of the sidebar and nothing else.
func TestStartChoiceOffersTheAreasOfTheSidebar(t *testing.T) {
	want := []string{"overview", "host", "security", "backups", "monitoring", "software", "network", "deployment", "control", "platform"}
	if len(areas()) != len(want) {
		t.Fatalf("the sidebar has %d areas, want %d", len(areas()), len(want))
	}
	for i, a := range areas() {
		if string(a.ID) != want[i] {
			t.Errorf("area %d is %q, want %q", i, a.ID, want[i])
		}
	}
}
