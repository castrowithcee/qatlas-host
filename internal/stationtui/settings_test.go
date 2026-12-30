package stationtui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// openSettings opens the settings with their command.
func (u person) openSettings() {
	u.Helper()
	name := strings.ToLower(u.model().text.Lookup(tuiparts.TextAreaPlatform))
	u.p.Press(append(append([]string{":"}, strings.Split(name, "")...), "enter")...)
	if u.model().settingsWindow == nil {
		u.Fatalf("no settings:\n%s", u.p.View())
	}
}

// settings opens the settings of a station that does not exist yet, on the first field; saves records what was written.
func settings(t *testing.T, saves *[]uiprefs.Prefs, fail error) person {
	t.Helper()
	c := testConfig(t, english, t.TempDir(), demoStation())
	c.SavePrefs = func(p uiprefs.Prefs) error { *saves = append(*saves, p); return fail }
	u := person{t, start(t, english, c)}
	u.openSettings()
	u.p.Press("enter")
	return u
}

func TestAThemeIsInForceAndStoredAtOnceWithoutASaveButton(t *testing.T) {
	var saves []uiprefs.Prefs
	u := settings(t, &saves, nil)
	old := u.model().prefs.Theme
	u.p.Press("enter", "down", "enter")
	if got := u.model().prefs.Theme; got == old || len(saves) != 1 || saves[0].Theme != got {
		t.Fatalf("theme %q after %q, saved %+v", got, old, saves)
	}
	u.misses(u.model().text.Lookup(kittui.TextKeySave))
	u.p.Press("esc", "esc") // the list of themes stays open
	u.on(kittui.ZoneRows, false)
}

func TestAFailedWriteKeepsTheThemeAndNamesTheReason(t *testing.T) {
	var saves []uiprefs.Prefs
	u := settings(t, &saves, errors.New("disk full in the example"))
	old := u.model().prefs.Theme
	u.p.Press("enter", "down", "enter")
	u.sees("disk full in the example")
	if got := u.model().prefs.Theme; got != old {
		t.Fatalf("theme %q, want %q", got, old)
	}
}

func TestAChangeOfTheLanguageKeepsTheWindowAndTheFocus(t *testing.T) {
	var saves []uiprefs.Prefs
	u := settings(t, &saves, nil)
	u.p.Press("pgdown", "enter", "down", "enter")
	if got := u.model().settings.Focused(); got != uiprefs.FieldLanguage {
		t.Fatalf("the focus is on %q:\n%s", got, u.p.View())
	}
	u.sees("Sprache")
	u.p.Press("esc")
	u.on(kittui.ZoneRows, false)
}

func TestTheTooltipSwitchIsFoundByTheSearchInForceAndToldToTheStore(t *testing.T) {
	var saves []uiprefs.Prefs
	u := settings(t, &saves, nil)
	u.p.Press("/", "t", "o", "o", "l", "t", "enter")
	if got := u.model().settings.Focused(); got != tuiparts.FieldTooltips {
		t.Fatalf("the search leads to %q:\n%s", got, u.p.View())
	}
	u.p.Press("enter", "down", "enter")
	if !u.model().Tooltips.Off || !u.model().ptr.Tip.Off || len(saves) != 1 {
		t.Fatalf("off %v after %d saves", u.model().Tooltips.Off, len(saves))
	}
}

// Closing leads back to the page as it was, with its row and its focus.
func TestClosingTheSettingsLeadsBackToEveryPage(t *testing.T) {
	existing := existingDir(t)
	for name, open := range map[string]func(testing.TB, tuitest.Env) *tuitest.Program{
		"start":  at("", t.TempDir(), false, "down"),
		"locked": at("", existing, false, "esc", "down"),
		"hosts":  at("", existing, true, "down"),
		"host":   at("", existing, true, "enter", "down"),
		"move":   at("", existing, true, "enter", "v", "space"),
	} {
		t.Run(name, func(t *testing.T) {
			u := person{t, open(t, english)}
			before, zone := u.p.View(), u.model().zone
			u.openSettings()
			u.p.Press("esc")
			if u.p.View() != before || u.model().zone != zone {
				t.Fatalf("not as before:\n%s\nwas\n%s", u.p.View(), before)
			}
		})
	}
}

func TestTheLockClosesTheSettings(t *testing.T) {
	u := person{t, at("", existingDir(t), true)(t, english)}
	u.openSettings()
	u.p.Press("ctrl+l")
	u.locked("web.example.org")
	u.openSettings()
	u.p.Press("esc")
	u.on(kittui.ZoneRows, false)
}

// Every section stands whole in both languages and widths and names no text that is missing.
func TestTheSettingsStandInBothLanguagesAndWidths(t *testing.T) {
	for lang, want := range map[i18n.Lang]map[kittui.SectionID][]string{
		i18n.English: {uiprefs.SectionLook: {"Settings", "Appearance", "theme", "icons"}, uiprefs.SectionGeneral: {"General", "language", "mouse", "tooltips"}},
		i18n.German:  {uiprefs.SectionLook: {"Einstellungen", "Aussehen", "Theme", "Statusangaben"}, uiprefs.SectionGeneral: {"Allgemein", "Sprache", "Maus", "Tooltips"}},
	} {
		for _, width := range []int{80, 120} {
			env := tuitest.Env{Language: lang, Width: width, Height: 30, Environ: english.Environ}
			u := person{t, start(t, env, testConfig(t, env, t.TempDir(), demoStation()))}
			u.openSettings()
			for section, texts := range want {
				u.model().settings.Show(section)
				u.model().Update(nil)
				if screen := u.model().screen; slices.ContainsFunc(texts, func(s string) bool { return !strings.Contains(strings.ToLower(screen), strings.ToLower(s)) }) {
					t.Errorf("%s at %d: %s lacks one of %v:\n%s", lang, width, section, texts, screen)
				}
			}
		}
	}
}

func TestStationShowsIconsAsPicturesWhereTheTerminalDrawsThem(t *testing.T) {
	c := testConfig(t, english, filepath.Join(t.TempDir(), "control"), nil)
	c.environ = []string{"TERM=xterm-kitty"}
	m, err := newModel(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if n := len(m.View().Images); n != 0 {
		t.Fatalf("%d pictures before the terminal answered", n)
	}
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	if len(m.View().Images) == 0 {
		t.Fatalf("no picture:\n%s", m.View().Content)
	}
}
