package stationtui

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// general opens Settings > General of a station that does not exist yet; saves records what was written.
func general(t *testing.T, saves *[]uiprefs.Prefs, fail error) person {
	t.Helper()
	c := testConfig(t, english, t.TempDir(), demoStation())
	c.SavePrefs = func(p uiprefs.Prefs) error { *saves = append(*saves, p); return fail }
	u := person{t, start(t, english, c)}
	u.p.Press("up", "down", "enter", "tab")
	return u
}

func TestAThemeIsInForceAndStoredAtOnce(t *testing.T) {
	var saves []uiprefs.Prefs
	u := general(t, &saves, nil)
	old := u.model().prefs.Theme
	u.p.Press("enter", "down", "enter")
	if got := u.model().prefs.Theme; got == old || len(saves) != 1 || saves[0].Theme != got {
		t.Fatalf("theme %q after %q, saved %+v", got, old, saves)
	}
}

func TestAFailedWriteKeepsTheThemeAndNamesTheReason(t *testing.T) {
	var saves []uiprefs.Prefs
	u := general(t, &saves, errors.New("disk full in the example"))
	old := u.model().prefs.Theme
	u.p.Press("enter", "down", "enter")
	u.sees("disk full in the example")
	if got := u.model().prefs.Theme; got != old {
		t.Fatalf("theme %q, want %q", got, old)
	}
}

func TestAChangeOfTheLanguageKeepsTheFocus(t *testing.T) {
	var saves []uiprefs.Prefs
	u := general(t, &saves, nil)
	u.p.Press("down", "enter", "down", "enter")
	if got := u.model().general.Focused(); got != uiprefs.FieldLanguage {
		t.Fatalf("the focus is on %q", got)
	}
	u.sees("Sprache")
}

func TestTheTooltipSwitchIsInForceAndToldToTheStore(t *testing.T) {
	var saves []uiprefs.Prefs
	u := general(t, &saves, nil)
	for range 10 {
		if u.model().general.Focused() == tuiparts.FieldTooltips {
			break
		}
		u.p.Press("down")
	}
	u.sees("tooltips")
	u.p.Press("enter", "down", "enter")
	if !u.model().Tooltips.Off || !u.model().ptr.Tip.Off || len(saves) != 1 {
		t.Fatalf("off %v after %d saves", u.model().Tooltips.Off, len(saves))
	}
}
