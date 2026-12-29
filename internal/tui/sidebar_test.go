package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// sidebarRow scrolls the sidebar until the entry whose row ends in title shows, and returns its line.
func sidebarRow(t *testing.T, m *Model, title string) (y int) {
	t.Helper()
	m.sidebar.Wheel(m.frame(), m.frameSpec(), -100)
	plain := strings.NewReplacer("[", " ", "]", " ") // without colour brackets mark the page shown
	for range 30 {
		width := m.frame().Workspace(m.frameSpec()).X
		for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
			if strings.HasSuffix(strings.TrimRight(plain.Replace(ansi.Cut(line, 0, width)), " │█▐"), title) {
				return y
			}
		}
		m.sidebar.Wheel(m.frame(), m.frameSpec(), 1)
	}
	t.Fatalf("the sidebar holds no entry %q:\n%s", title, m.render())
	return 0
}

// clickSidebar clicks the entry of the sidebar whose row ends in title.
func clickSidebar(t *testing.T, m *Model, title string) {
	t.Helper()
	clickAt(m, 8, sidebarRow(t, m, title))
}

// content is the screen without the sidebar.
func content(m *Model) string {
	lines, room := strings.Split(m.render(), "\n"), m.frame().Workspace(m.frameSpec())
	for i, line := range lines {
		lines[i] = ansi.TruncateLeft(line, room.X, "")
	}
	return strings.Join(lines[room.Y:room.Y+room.Height], "\n")
}

// place is what the frame marks as shown.
func place(m *Model) kittui.PathChoice {
	spec := m.frameSpec()
	return kittui.PathChoice{Area: spec.ActiveArea, Tab: spec.ActiveTab, Section: spec.ActiveSection}
}

// places are the entries of the sidebar without the areas that hold pages, in their order.
func places(m *Model) (all []kittui.PathChoice) {
	for _, a := range m.frameSpec().Areas {
		if len(a.Tabs) == 0 {
			all = append(all, kittui.PathChoice{Area: a.ID, Tab: kittui.TabID(a.ID)})
		}
		for _, tab := range a.Tabs {
			if len(tab.Sections) == 0 {
				all = append(all, kittui.PathChoice{Area: a.ID, Tab: tab.ID})
			}
			for _, s := range tab.Sections {
				all = append(all, kittui.PathChoice{Area: a.ID, Tab: tab.ID, Section: s.ID})
			}
		}
	}
	return all
}

// everyPlaceModel shows every area and page, on a screen lower than the sidebar.
func everyPlaceModel(t *testing.T, width int) *Model {
	t.Helper()
	m, _ := deployModel(t, i18n.English, instanceDeploy(), 1000, width, goldenRows, true)
	readSwitch(m, demoFreeProposals(t, false))
	m.ctl.areaSrc, m.ctl.on, m.mouseOn = func() bool { return true }, true, true
	m.enter(areaOverview)
	m.setZone(kittui.ZoneSidebar)
	m.render()
	return m
}

func TestTheKeysOfTheSidebarReachEveryPageAndSection(t *testing.T) {
	m := everyPlaceModel(t, wideWidth)
	for _, a := range m.shownAreas() {
		// From the top: the areas above stay folded, so the area is as many entries down as it stands in the list.
		if m.enter(areaOverview); a.ID == areaOverview {
			m.enter(areaSettings)
		}
		m.setZone(kittui.ZoneSidebar)
		send(m, "home", "left")
		for range slices.Index(areaIDs(m), a.ID) {
			send(m, "down")
		}
		send(m, "enter")
		if a.ID == areaPlatform {
			if !m.set.pane.open {
				t.Fatal("Settings opens no window")
			}
			send(m, "esc")
			wantZone(t, m, kittui.ZoneSidebar)
			continue
		}
		if m.tabArea() != a.ID {
			t.Fatalf("the entry of %s leads to %s", a.ID, m.tabArea())
		}
		var seen []kittui.PathChoice
		for ok := true; ok; ok = m.tabArea() == a.ID && !slices.Contains(seen, place(m)) {
			seen = append(seen, place(m))
			wantZone(t, m, kittui.ZoneSidebar)
			send(m, "next")
		}
		want := slices.DeleteFunc(places(m), func(c kittui.PathChoice) bool { return c.Area != a.ID })
		if a.ID == areaControl {
			want[0].Tab = seen[0].Tab
		}
		if !slices.Equal(seen, want) {
			t.Errorf("%s: the keys reached %v, want %v", a.ID, seen, want)
		}
	}
}

// clickPlace scrolls the sidebar to the entry of a place and clicks it.
func clickPlace(t *testing.T, m *Model, want kittui.PathChoice) {
	t.Helper()
	m.sidebar.Wheel(m.frame(), m.frameSpec(), -100)
	for range 30 {
		m.render()
		for y := range m.height {
			if hit := m.mouseMap.Hit(8, y); hit.Zone == kittui.ZoneSidebar && (kittui.PathChoice{Area: hit.Area, Tab: hit.Tab, Section: hit.Section}) == want {
				m.clicks = kittui.Clicks{} // else this were the second click of a double one
				clickAt(m, 8, y)
				return
			}
		}
		m.sidebar.Wheel(m.frame(), m.frameSpec(), 1)
	}
	t.Fatalf("the sidebar holds no entry for %v:\n%s", want, m.render())
}

func TestAClickReachesEveryPageAndSection(t *testing.T) {
	m := everyPlaceModel(t, wideWidth)
	for _, want := range places(m) {
		if section, ok := paneTabs[settingsPage(want.Tab)]; ok {
			send(m, "tab:platform/storage") // its entries stand under the area shown
			clickPlace(t, m, want)
			if got := m.set.pane.view.Section(); !m.set.pane.open || got != section {
				t.Errorf("a click on %v opens the settings at %q", want, got)
			}
			send(m, "esc")
			continue
		}
		if want.Area == areaPlatform {
			m.enter(areaSettings)
			clickPlace(t, m, want)
			wantZone(t, m, kittui.ZoneSidebar)
			continue
		}
		clickPlace(t, m, kittui.PathChoice{Area: want.Area})
		if m.tabArea() != want.Area {
			t.Fatalf("a click on %s leads to %s", want.Area, m.tabArea())
		}
		if want.Area == areaControl {
			continue
		}
		clickPlace(t, m, want)
		if place(m) != want {
			t.Errorf("a click on %v leads to %v", want, place(m))
		}
		wantZone(t, m, kittui.ZoneSidebar)
	}
}

// On a narrow terminal the strip stands. Its areas open a list of their pages, and the names lie over the content.
func TestTheStripReachesThePagesByKeyAndClick(t *testing.T) {
	for name, open := range map[string]func(t *testing.T, m *Model){
		"list by key": func(_ *testing.T, m *Model) { send(m, "home", "down", "enter", "down", "enter") },
		"list by click": func(t *testing.T, m *Model) {
			x, y := cellOf(t, m, "◎")
			clickAt(m, x, y)
			x, y = cellOf(t, m, "Groups")
			clickAt(m, x, y)
		},
		"names by key": func(_ *testing.T, m *Model) { send(m, "|", "down", "down", "right", "down", "down", "enter") },
	} {
		t.Run(name, func(t *testing.T) {
			m := everyPlaceModel(t, 80)
			if strings.Contains(m.render(), "Software") {
				t.Fatalf("no strip:\n%s", m.render())
			}
			open(t, m)
			if m.sys.page != pageGroups || m.area != areaSystem || m.sidebarOpen() {
				t.Fatalf("%s/%s, open %v:\n%s", m.area, m.activeTab(), m.sidebarOpen(), m.render())
			}
			wantZone(t, m, kittui.ZoneSidebar)
		})
	}
}

func TestTheSidebarOverTheContentTakesAllInputUntilItCloses(t *testing.T) {
	for name, closeIt := range map[string]func(m *Model){
		"esc":    func(m *Model) { send(m, "esc") },
		"key":    func(m *Model) { send(m, "|") },
		"beside": func(m *Model) { clickAt(m, 70, 8) },
	} {
		t.Run(name, func(t *testing.T) {
			m := everyPlaceModel(t, 80)
			send(m, "go:stacks")
			before := m.render()
			send(m, "|")
			if !m.sidebarOpen() || !strings.Contains(m.render(), "Software") {
				t.Fatalf("not open:\n%s", m.render())
			}
			send(m, "m", "q", "?", ":", "n", "u")
			m.Update(tea.PasteMsg{Content: "text"})
			wheelAt(m, 70, 8, tea.MouseWheelDown)
			if m.navOpen() || m.helpOpen || m.cmdline != nil || m.modal != nil || !m.sidebarOpen() {
				t.Fatalf("the page took input:\n%s", m.render())
			}
			closeIt(m)
			if m.sidebarOpen() || m.render() != before {
				t.Fatalf("the page is not as before:\n%s", m.render())
			}
		})
	}
}

func TestAQuestionClosesTheSidebarOverTheContent(t *testing.T) {
	m := everyPlaceModel(t, 80)
	send(m, "|")
	m.askArea(false, nil)
	m.Update(nil)
	if send(m, "n"); m.modal != nil || m.sidebarOpen() {
		t.Fatal("the question does not have the keys, or the sidebar came back")
	}
}

func TestTheWheelScrollsTheSidebarAndLeavesThePage(t *testing.T) {
	m := everyPlaceModel(t, wideWidth)
	if strings.Contains(m.render(), "Settings") {
		t.Fatal("the whole sidebar fits, so nothing scrolls")
	}
	for range 5 {
		wheelAt(m, 8, 6, tea.MouseWheelDown)
	}
	if !strings.Contains(m.render(), "Settings") || m.area != areaOverview {
		t.Fatalf("area %s:\n%s", m.area, m.render())
	}
}

func TestTheSidebarKeyActsInEveryZoneButNotWhileTyping(t *testing.T) {
	m := everyPlaceModel(t, wideWidth)
	send(m, "go:runs")
	for _, zone := range m.zones() {
		m.setZone(zone)
		for _, collapsed := range []bool{true, false} {
			send(m, "|")
			if m.prefs.SidebarCollapsed != collapsed || m.area != areaRuns {
				t.Fatalf("%s: collapsed %v in %s", zone, m.prefs.SidebarCollapsed, m.area)
			}
		}
	}
	send(m, "/", "|")
	if m.prefs.SidebarCollapsed || m.runsList.Query() != "|" {
		t.Fatalf("collapsed %v, search %q", m.prefs.SidebarCollapsed, m.runsList.Query())
	}
}

// NewKeymap rejects a key two actions of a page share, so the table proves that the key is free on every page.
func TestTheSidebarKeyIsFreeOnEveryPage(t *testing.T) {
	keys, err := kittui.NewKeymap(keyTable(), kittui.CharsetASCII)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range keys.Actions() {
		if a.ID == actSidebar && len(a.Pages) > 0 {
			t.Fatalf("the action is tied to the pages %v", a.Pages)
		}
		for _, key := range tuiparts.SidebarAction().DefaultKeys {
			if a.ID != actSidebar && slices.Contains(a.DefaultKeys, key) {
				t.Errorf("%s has the key %s too", a.ID, key)
			}
		}
	}
}

// The width and the state of the sidebar are kept on the device and hold after a new start.
func TestTheSidebarKeepsItsWidthAndStateOverARestart(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	start := func() *Model {
		prefs, warnings := uiprefs.Load(path, schema)
		if len(warnings) != 0 {
			t.Fatal(warnings)
		}
		c := testConfig(i18n.English, demoBackend(), kittui.CharsetUnicode)
		c.prefs, c.mouse, c.savePrefs = prefs, true, func(p uiprefs.Prefs) error { return tuiparts.SavePrefs(path, p, schema, nil) }
		m, err := newModel(c)
		if err != nil {
			t.Fatal(err)
		}
		m.Update(tea.WindowSizeMsg{Width: wideWidth, Height: goldenRows})
		m.render()
		return m
	}
	m := start()
	m.Update(tea.MouseClickMsg{X: kittui.SidebarDefaultWidth, Y: 6, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 31, Y: 7, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 31, Y: 7, Button: tea.MouseLeft})
	m = start()
	if room := m.frame().Workspace(m.frameSpec()); room.X != 32 || m.prefs.SidebarCollapsed {
		t.Fatalf("the content starts at %d, collapsed %v", room.X, m.prefs.SidebarCollapsed)
	}
	send(m, "|")
	m = start()
	if room := m.frame().Workspace(m.frameSpec()); room.X != 6 || m.prefs.SidebarWidth != 31 {
		t.Fatalf("the content starts at %d, width %d", room.X, m.prefs.SidebarWidth)
	}
}

func TestAFailedSaveOfTheSidebarIsReported(t *testing.T) {
	s := &savedPrefs{err: os.ErrPermission}
	m := generalModel(t, s)
	send(m, "|")
	if len(s.calls) != 1 || !m.prefs.SidebarCollapsed {
		t.Fatalf("saves %d, collapsed %v", len(s.calls), m.prefs.SidebarCollapsed)
	}
	contains(t, m, "permission denied")
}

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

func TestGeneralOffersNoNavigation(t *testing.T) {
	m := generalModel(t, &savedPrefs{})
	send(m, toGeneral...)
	if _, ok := m.set.pane.view.Values()[uiprefs.FieldNavigation]; ok {
		t.Fatal("General offers a form of the navigation")
	}
}

// The goldens of the sidebar: every area and page, more of them than the screen has rows, at the start and at the end,
// collapsed, and over the content of a narrow terminal.
func TestGoldenSidebar(t *testing.T) {
	for state, keys := range map[string][]string{"top": nil, "end": {"end"}, "firewall": {"tab:security/firewall", "next"},
		"collapsed": {"|", "tab:host/groups"}, "list": {"home", "down", "right"}} {
		for name, lang := range goldenLangs {
			for size, width := range map[string]int{"80": 80, "120": wideWidth} {
				t.Run(state+"."+name+"."+size, func(t *testing.T) {
					m, _ := deployModel(t, lang, instanceDeploy(), 1000, width, settingsRows, true)
					readSwitch(m, demoFreeProposals(t, false))
					m.enter(areaOverview)
					m.setZone(kittui.ZoneSidebar)
					send(m, "tab:deployment/credentials")
					send(m, keys...)
					screen := m.render()
					checkScreen(t, screen, width, settingsRows)
					checkGolden(t, "sidebar."+state+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

// A form stands beside the sidebar, so a click on another page of the area leaves it, and asks first once it holds
// something typed.
func TestAClickOnAnotherPageLeavesTheOpenForm(t *testing.T) {
	to := kittui.PathChoice{Area: areaNetwork, Tab: kittui.TabID(netAddresses)}
	m, _ := vpnModel(t, i18n.English, vpnRead{wireGuardOn: true})
	m.mouseOn = true
	send(m, "n")
	from := place(m)
	clickPlace(t, m, to)
	if m.set.form != nil || place(m) != to {
		t.Fatalf("form open %v on %v", m.set.form != nil, place(m))
	}

	m, _ = vpnModel(t, i18n.English, vpnRead{wireGuardOn: true})
	m.mouseOn = true
	send(m, append(keys("n"), typed("vpn.example.org")...)...)
	clickPlace(t, m, to)
	if m.modal == nil || m.set.form == nil || place(m) != from {
		t.Fatalf("the typed name is left without a question:\n%s", m.render())
	}
	send(m, "y")
	if m.set.form != nil || place(m) != to {
		t.Fatalf("form open %v on %v", m.set.form != nil, place(m))
	}
}
