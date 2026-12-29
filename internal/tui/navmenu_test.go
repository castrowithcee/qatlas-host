package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// menuModel is a started model with the mouse on and the focus on the sidebar.
func menuModel(t *testing.T, rows int) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, rows)
	m.mouseOn = true
	m.setZone(kittui.ZoneSidebar)
	m.render()
	return m
}

func TestAreasPassTheCheckOfTheMenu(t *testing.T) {
	m := menuModel(t, goldenRows)
	nav, err := kittui.NewPathNav(pathNavKeys(), m.keys, m.text)
	if err != nil {
		t.Fatal(err)
	}
	if err := nav.CheckAreas(areas()); err != nil {
		t.Fatal(err)
	}
}

func TestTheFrameTakesTheSidebar(t *testing.T) {
	m := menuModel(t, goldenRows)
	if err := kittui.CheckFrame(m.frameSpec()); err != nil {
		t.Fatal(err)
	}
}

func TestTheMenuOpensByKeyAndCommandAndClosesWithEsc(t *testing.T) {
	m := menuModel(t, goldenRows)
	for name, open := range map[string]func(){"key": func() { send(m, "m") }, "command": func() { runCommand(m, "menu") }} {
		open()
		if !m.navOpen() {
			t.Fatalf("the %s opens no menu", name)
		}
		send(m, "esc")
		if m.navOpen() || m.area != areaStacks {
			t.Fatalf("esc: open %v, area %s", m.navOpen(), m.area)
		}
	}
}

func TestAChoiceOfTheMenuShowsItsPage(t *testing.T) {
	// Rows more than the golden size, so the menu shows every page.
	m := menuModel(t, goldenRows+40)
	send(m, "m")
	x, y := cellOf(t, m, "Control stations")
	clickAt(m, x, y)
	if m.navOpen() || m.area != areaSystem || m.sys.page != pageStations {
		t.Fatalf("open %v, area %s", m.navOpen(), m.area)
	}
	wantZone(t, m, kittui.ZoneSidebar)
	send(m, "m", "down", "enter")
	if m.navOpen() || m.sys.page != pageServices {
		t.Fatalf("open %v, page %s", m.navOpen(), m.sys.page)
	}
}
