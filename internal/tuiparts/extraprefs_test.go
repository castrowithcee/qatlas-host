package tuiparts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestLoadTooltips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tui.yaml")
	for content, want := range map[string]struct {
		off  bool
		warn bool
	}{"": {}, "mouse: true\n": {}, "tooltips: false\n": {off: true}, "tooltips: true\n": {}, "tooltips: maybe\n": {warn: true}} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		off, warnings := LoadTooltips(path)
		if off != want.off || (len(warnings) > 0) != want.warn {
			t.Errorf("%q: off %v, warnings %v", content, off, warnings)
		}
	}
	if off, warnings := LoadTooltips(path + ".none"); off || warnings != nil {
		t.Errorf("a missing file: off %v, %v", off, warnings)
	}
}

func TestSavePrefsKeepsTheKeysOfTheOtherInterface(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tui.yaml")
	schema := uiprefs.Schema{Themes: []string{"terminal"}, Areas: []string{"a"}, DefaultArea: "a"}
	if err := SavePrefs(path, uiprefs.Default(schema), schema, map[string]any{SudoForgetKey: 10}); err != nil {
		t.Fatal(err)
	}
	if err := SavePrefs(path, uiprefs.Default(schema), schema, map[string]any{TooltipsKey: false}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"sudo_forget_minutes: 10", "tooltips: false"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in\n%s", want, data)
		}
	}
	if _, warnings := uiprefs.Load(path, schema); warnings != nil {
		t.Errorf("warnings %v", warnings)
	}
}
