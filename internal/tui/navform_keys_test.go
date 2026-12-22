package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// formModel is a started model on the form, with the mouse on.
func formModel(t *testing.T, form string) *Model {
	t.Helper()
	return formModelRows(t, form, goldenRows)
}

func formModelRows(t *testing.T, form string, rows int) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, rows)
	m.prefs.Navigation, m.mouseOn = form, true
	m.setZone(kittui.ZoneTabs)
	m.render()
	return m
}

func TestAreasPassThePathNavigationCheck(t *testing.T) {
	m := formModel(t, uiprefs.NavigationPathLine)
	nav, err := kittui.NewPathNav(pathNavKeys(), m.keys, m.text)
	if err != nil {
		t.Fatal(err)
	}
	if err := nav.CheckAreas(areas()); err != nil {
		t.Fatal(err)
	}
}

func TestPathFormsMoveTheFocusBetweenTheNavigationAndTheWork(t *testing.T) {
	for _, form := range []string{uiprefs.NavigationPathLine, uiprefs.NavigationPathHeader} {
		m := formModel(t, form)
		if f := m.frameSpec(); f.Focus != kittui.ZonePath || !f.PathFocusArea || f.Nav != navForm(form) {
			t.Fatalf("%s: frame focus %s, area %v", form, f.Focus, f.PathFocusArea)
		}
		send(m, "down")
		wantZone(t, m, kittui.ZoneRows)
		if m.frameSpec().Focus != kittui.ZoneRows {
			t.Fatalf("%s: the frame keeps the path focus", form)
		}
		send(m, "up") // the tab section of Deployment
		wantZone(t, m, kittui.ZoneSubtabs)
		send(m, "go:settings", "up") // settings: its tab section
		send(m, "esc")
		if m.frameSpec().Focus != kittui.ZonePath {
			t.Fatalf("%s: no path focus in settings", form)
		}
	}
}

func TestPathFocusStepsBetweenTheSectionsAndEnterOpensThem(t *testing.T) {
	m := formModel(t, uiprefs.NavigationPathLine)
	send(m, "go:settings")
	m.setZone(kittui.ZoneTabs)
	send(m, "right")
	wantZone(t, m, kittui.ZoneSubtabs)
	if m.frameSpec().PathFocusArea {
		t.Fatal("the focus is on the area section")
	}
	send(m, "enter")
	if !m.navOpen() {
		t.Fatal("enter on the tab section opens nothing")
	}
	send(m, "esc")
	send(m, "left")
	wantZone(t, m, kittui.ZoneTabs)
	send(m, "m")
	if !m.navOpen() {
		t.Fatal("m opens no overview")
	}
	send(m, "esc")
	if m.navOpen() || m.area != areaSettings {
		t.Fatalf("esc: open %v, area %s", m.navOpen(), m.area)
	}
}

func TestChoiceFormEnterOpensTheAreasAndLeftRightStepThem(t *testing.T) {
	m := formModel(t, uiprefs.NavigationHeaderChoice)
	if f := m.frameSpec(); f.Focus != kittui.ZoneTabs || f.Nav != kittui.NavHeaderChoice {
		t.Fatalf("frame focus %s", f.Focus)
	}
	send(m, "enter")
	if !m.navOpen() {
		t.Fatal("enter on the field opens no areas")
	}
	send(m, "esc")
	send(m, "right")
	if m.tabArea() != areaPlatform {
		t.Fatalf("right: area %s", m.tabArea())
	}
	send(m, "m")
	if !m.navOpen() {
		t.Fatal("m opens no overview")
	}
}

func TestTabsOpenTheMenuAndEnterGoesDown(t *testing.T) {
	m := formModel(t, uiprefs.NavigationTabs)
	send(m, "m")
	if !m.navOpen() {
		t.Fatal("m opens no overview on tabs")
	}
	send(m, "esc")
	send(m, "enter")
	wantZone(t, m, kittui.ZoneSubtabs)
}

func TestMenuChoiceSwitchesTheAreaOnTabs(t *testing.T) {
	// Rows more than the golden size: the action bar of Stacks, the Overview, the five pages of Security, the three of
	// Backups, Monitoring with its two pages, Software with its two pages and Network with its two take them from the
	// menu.
	m := formModelRows(t, uiprefs.NavigationTabs, goldenRows+22)
	send(m, "m")
	// The overlay shows the pages around the current one; a page of another area switches to that area.
	x, y := cellOf(t, m, "Control stations")
	clickAt(m, x, y)
	if m.navOpen() || m.area != areaSystem || m.sys.page != pageStations {
		t.Fatalf("open %v, area %s", m.navOpen(), m.area)
	}
	m = formModel(t, uiprefs.NavigationTabs)
	send(m, "m")
	send(m, "down")
	send(m, "enter")
	if m.navOpen() {
		t.Fatal("a keyboard choice left the overview open")
	}
}

func TestAClickOnThePathOpensTheOverviewAndAChoiceSwitchesTheArea(t *testing.T) {
	// Two rows more than the golden size: the action bar of the Stacks area takes one of the overview's rows.
	m := formModelRows(t, uiprefs.NavigationPathLine, goldenRows+9)
	x, y := cellOf(t, m, "Stacks")
	clickAt(m, x, y)
	if !m.navOpen() {
		t.Fatal("the click on the area section opened nothing")
	}
	x, y = cellOf(t, m, "Runs")
	clickAt(m, x, y)
	if m.navOpen() || m.area != areaRuns {
		t.Fatalf("open %v, area %s", m.navOpen(), m.area)
	}
}

func TestAClickOnTheChoiceFieldOpensTheAreas(t *testing.T) {
	m := formModel(t, uiprefs.NavigationHeaderChoice)
	x, y := cellOf(t, m, "Deployment")
	clickAt(m, x, y)
	if !m.navOpen() {
		t.Fatal("the click on the field opened nothing")
	}
}

// The goldens of the navigation forms: the System area, whose sub-tab line makes the path two sections, with
// the focus on the navigation; narrow and wide, in English and German.
func TestGoldenNavigationForms(t *testing.T) {
	sizes := map[string]int{"narrow": narrowWidth, "wide": wideWidth}
	for _, form := range []string{uiprefs.NavigationPathLine, uiprefs.NavigationPathHeader, uiprefs.NavigationHeaderChoice} {
		for name, lang := range goldenLangs {
			for size, width := range sizes {
				t.Run(form+"."+name+"."+size, func(t *testing.T) {
					m := newTestModel(t, lang, demoBackend(), width, goldenRows)
					m.prefs.Navigation = form
					send(m, "go:system")
					m.setZone(kittui.ZoneSubtabs)
					screen := m.render()
					checkScreen(t, screen, width, goldenRows)
					checkGolden(t, "navigation."+form+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

func TestTheMenuCommandOpensTheOverviewInEveryForm(t *testing.T) {
	m := formModel(t, uiprefs.NavigationPathLine)
	runCommand(m, "menu")
	if !m.navOpen() {
		t.Fatal("the menu command opens no overview on the path line")
	}
	m = formModel(t, uiprefs.NavigationTabs)
	runCommand(m, "menu")
	if !m.navOpen() {
		t.Fatal("the menu command opens no overview on the tab line")
	}
}
