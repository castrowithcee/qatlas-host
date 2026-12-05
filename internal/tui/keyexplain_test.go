package tui

import (
	"maps"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// TestEveryActionHasASentence keeps the action overview complete: every action of the table has a sentence in both
// languages.
func TestEveryActionHasASentence(t *testing.T) {
	cat := kittui.ModuleCatalog()
	for lang, texts := range catalog() {
		maps.Copy(cat[lang], texts)
	}
	for _, a := range keyTable() {
		if a.Explain == "" {
			t.Errorf("%s: no sentence", a.ID)
			continue
		}
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			texts := cat[lang]
			if texts[a.Explain] == "" {
				t.Errorf("%s: no %s sentence %s", a.ID, lang, a.Explain)
			}
		}
	}
}

func TestEveryKeyNoteNamesAnActionOfTheTable(t *testing.T) {
	have := map[kittui.ActionID]bool{}
	for _, a := range keyTable() {
		have[a.ID] = true
	}
	for _, n := range keyNotes {
		if !have[n.action] {
			t.Errorf("note for unknown action %s", n.action)
		}
	}
}
