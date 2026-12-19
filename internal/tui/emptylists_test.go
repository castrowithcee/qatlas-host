package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// An empty list says how it fills, and every key it names is written out.
func TestEmptyListsNameTheNextStep(t *testing.T) {
	ids := []kittui.TextID{textGrantsNone, textHooksNone, textPropEmpty, textHostPropEmpty, textRunsEmpty, textOvNoRuns, textCtEmpty, textCtEngineEmpty, textCtNoneOfStack}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 30)
		for _, id := range ids {
			if text := m.text.Lookup(id); strings.Count(text, ". ") == 0 || strings.ContainsAny(text, "{}") {
				t.Errorf("%s: %q names no next step", id, text)
			}
		}
	}
}
