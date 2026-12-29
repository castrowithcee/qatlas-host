package stationtui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// A file with any navigation an earlier version offered loads on the sidebar without a warning.
func TestEveryStoredNavigationLoadsAsTheSidebar(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{uiprefs.NavigationTabs, uiprefs.NavigationPathLine, uiprefs.NavigationPathHeader,
		uiprefs.NavigationHeaderChoice, uiprefs.NavigationSidebar} {
		path := filepath.Join(t.TempDir(), "tui.yaml")
		if err := os.WriteFile(path, []byte("language: deutsch\nnavigation: "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, warnings := uiprefs.Load(path, schema)
		if len(warnings) != 0 || got.Navigation != uiprefs.NavigationSidebar || got.Language != uiprefs.LanguageGerman {
			t.Errorf("%s: %+v, warnings %v", name, got, warnings)
		}
	}
}

// room is where the content starts, right of the sidebar.
func room(u person) int { m := u.model(); return m.frame().Workspace(m.frameSpec()).X }

func (u person) on(area kittui.AreaID, zone kittui.FocusZone) {
	u.Helper()
	if m := u.model(); m.area != area || m.zone != zone {
		u.Fatalf("on %s with the focus on %s, want %s on %s:\n%s", m.area, m.zone, area, zone, u.p.View())
	}
}

func TestTheSidebarKeepsItsWidthAndStateOverARestart(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	dir := t.TempDir()
	begin := func() person {
		prefs, warnings := uiprefs.Load(path, schema)
		if len(warnings) != 0 {
			t.Fatal(warnings)
		}
		c := testConfig(t, english, dir, demoStation())
		c.Prefs = prefs
		c.Prefs.MouseEnabled = true
		c.SavePrefs = func(p uiprefs.Prefs) error { return tuiparts.SavePrefs(path, p, schema, nil) }
		return person{t, start(t, english, c)}
	}
	u := begin()
	u.p.Send(tea.MouseClickMsg{X: kittui.SidebarDefaultWidth, Y: 6, Button: tea.MouseLeft})
	u.p.Send(tea.MouseMotionMsg{X: 31, Y: 7, Button: tea.MouseLeft})
	u.p.Send(tea.MouseReleaseMsg{X: 31, Y: 7, Button: tea.MouseLeft})
	u = begin()
	if got := room(u); got != 32 || u.model().prefs.SidebarCollapsed {
		t.Fatalf("the content starts at %d:\n%s", got, u.p.View())
	}
	u.p.Press("|")
	u = begin()
	if got := room(u); got != 6 || u.model().prefs.SidebarWidth != 31 {
		t.Fatalf("the content starts at %d, width %d", got, u.model().prefs.SidebarWidth)
	}
}

func TestTheKeysReachThePagesAndLeaveTheContent(t *testing.T) {
	u := person{t, start(t, english, testConfig(t, english, t.TempDir(), demoStation()))}
	u.p.Press("up")
	u.on(areaControl, kittui.ZoneSidebar)
	u.p.Press("down", "enter")
	u.on(areaPlatform, kittui.ZoneSidebar)
	u.p.Press("down")
	u.on(areaPlatform, kittui.ZoneSidebar)
	u.p.Press("enter") // the page shown
	u.on(areaPlatform, kittui.ZoneForm)
	u.p.Press("esc")
	u.on(areaPlatform, kittui.ZoneSidebar)
	u.p.Press("tab")
	u.on(areaPlatform, kittui.ZoneForm)
	u.p.Press("ctrl+space")
	if !u.model().windows.Active() {
		t.Fatalf("ctrl+space opens no overview:\n%s", u.p.View())
	}
	u.sees("sidebar")
}

// click clicks the row of the sidebar that shows title.
func (u person) clickSidebar(title string) {
	u.Helper()
	for y, line := range strings.Split(ansi.Strip(u.p.View()), "\n") {
		if strings.Contains(ansi.Cut(line, 0, room(u)), title) {
			u.p.Click(3, y)
			return
		}
	}
	u.Fatalf("the sidebar holds no %q:\n%s", title, u.p.View())
}

func TestTheMouseReachesThePagesAndTheWheelLeavesThem(t *testing.T) {
	u := person{t, start(t, english, testConfig(t, english, t.TempDir(), demoStation()))}
	u.clickSidebar("Settings")
	u.on(areaPlatform, kittui.ZoneSidebar)
	u.p.Send(tea.MouseWheelMsg{X: 3, Y: 6, Button: tea.MouseWheelDown})
	u.on(areaPlatform, kittui.ZoneSidebar)
	u.clickSidebar("Control")
	u.on(areaControl, kittui.ZoneSidebar)
}

// On a narrow terminal the strip stands; the names lie over the content and take every key until they close.
func TestTheSidebarOverANarrowScreenTakesAllInput(t *testing.T) {
	env := english
	env.Width = 80
	u := person{t, start(t, env, testConfig(t, env, t.TempDir(), demoStation()))}
	before := u.p.View()
	u.p.Press("|", "m", "q", ":", "H")
	u.sees("Settings")
	if !u.model().sidebar.Open(env.Width) || u.model().windows.Active() || u.p.Quit() {
		t.Fatalf("the page took input:\n%s", u.p.View())
	}
	u.p.Press("esc")
	if u.p.View() != before {
		t.Fatalf("the page is not as before:\n%s", u.p.View())
	}
}

func TestTheSidebarStandsInBothLanguagesAndWidths(t *testing.T) {
	for lang, title := range map[i18n.Lang]string{i18n.English: "Settings", i18n.German: "Einstellungen"} {
		for _, width := range []int{80, 120} {
			env := tuitest.Env{Language: lang, Width: width, Height: 30, Environ: english.Environ}
			u := person{t, start(t, env, testConfig(t, env, t.TempDir(), demoStation()))}
			if wide := width >= kittui.SidebarMinWidth; (room(u) > 6) != wide {
				t.Errorf("%s at %d: the content starts at %d:\n%s", lang, width, room(u), u.p.View())
			}
			u.p.Press("up", "down", "enter")
			u.sees(title)
		}
	}
}
