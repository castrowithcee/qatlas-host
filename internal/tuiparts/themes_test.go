package tuiparts

import (
	"slices"
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestTheDarkThemesOfTheKitAreOfferedBesideTheStoredOnes(t *testing.T) {
	set, err := NewThemeSet()
	if err != nil {
		t.Fatal(err)
	}
	builtin, err := kittui.NewThemeSet(nil)
	if err != nil {
		t.Fatal(err)
	}
	// Every theme that could be stored before stays.
	for _, name := range append(builtin.Names(), "dark", "pastel") {
		if !slices.Contains(set.Names(), name) {
			t.Errorf("theme %q is not offered", name)
		}
	}
}
