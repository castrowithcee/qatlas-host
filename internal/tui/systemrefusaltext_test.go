package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The refusals of the System area name their way through qhost in both languages.
func TestSystemRefusalsNameTheirWay(t *testing.T) {
	for _, tt := range []struct {
		lang  i18n.Lang
		admin string
		name  string
	}{{i18n.English, "System › Users", "Choose another name."}, {i18n.German, "System › Benutzer", "Wähle einen anderen Namen."}} {
		m, _ := systemModel(t, tt.lang, wideWidth, 40)
		for _, id := range []kittui.TextID{textSelfAdmin, textSelfLock, textSelfDelete} {
			if got := m.text.Lookup(id); !strings.Contains(got, tt.admin) {
				t.Errorf("%v %q does not name %q", tt.lang, got, tt.admin)
			}
		}
		if got := m.text.Lookup(textLastAdmin, "ada"); !strings.Contains(got, tt.admin) {
			t.Errorf("%v %q does not name %q", tt.lang, got, tt.admin)
		}
		for _, id := range []kittui.TextID{textProblemUserTaken, textProblemGroupTaken} {
			if got := m.text.Lookup(id); !strings.Contains(got, tt.name) {
				t.Errorf("%v %q does not name %q", tt.lang, got, tt.name)
			}
		}
	}
}
