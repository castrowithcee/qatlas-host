package tuiparts

import (
	"os"
	"path/filepath"
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestStatusBarStandsAtTheBottomUnlessTheTopWasStored(t *testing.T) {
	schema := uiprefs.Schema{Themes: []string{kittui.ThemeTerminal}, Areas: []string{"a"}, DefaultArea: "a", StatusBar: true}
	for _, tc := range []struct {
		name, file string // no file where empty
		bottom     bool
	}{
		{"no file", "", true},
		{"no key", "language: deutsch\n", true},
		{"top", "status_bar: false\n", false},
		{"bottom", "status_bar: true\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tui.yaml")
			if tc.file != "" {
				if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			// The second round is the next start after a save.
			for start := range 2 {
				p, warnings := LoadPrefs(path, schema)
				if len(warnings) != 0 || p.StatusBar != tc.bottom {
					t.Fatalf("start %d: bottom %t, warnings %v", start, p.StatusBar, warnings)
				}
				if err := SavePrefs(path, p, schema, nil); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestBothInterfacesDrawFieldsFlat(t *testing.T) {
	keys, err := NewKeymap(CommonActions(), kittui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if keys.Look() != kittui.FieldsFlat || keys.Page(MessagesPage).Look() != kittui.FieldsFlat {
		t.Fatal("the key table of the interfaces does not ask for the flat look")
	}
}
