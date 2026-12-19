package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// sectionRow is the screen row of the section line: below the header, the tab line and the sub-tab line.
const sectionRow = 3

var detailSectionTitles = []string{"Overview", "Update rules", "Backup", "Compose", "Check"}

// clickSection clicks the section title on the section line.
func clickSection(t *testing.T, m *Model, title string) {
	t.Helper()
	line := strings.Split(m.render(), "\n")[sectionRow]
	i := strings.Index(line, title)
	if i < 0 {
		t.Fatalf("%q is not on the section line %q", title, line)
	}
	clickAt(m, len([]rune(line[:i])), sectionRow)
}

// wantSectionLine checks that the detail stands under Deployment > Stacks with the section line drawn.
func wantSectionLine(t *testing.T, m *Model, section detailTab) {
	t.Helper()
	spec := m.frameSpec()
	if spec.ActiveArea != areaDeployment || spec.ActiveTab != kittui.TabID(areaStacks) || spec.ActiveSection != kittui.NavSectionID(section) {
		t.Fatalf("the frame marks %s > %s > %s, want deployment > stacks > %s", spec.ActiveArea, spec.ActiveTab, spec.ActiveSection, section)
	}
	line := strings.Split(m.render(), "\n")[sectionRow]
	for _, title := range detailSectionTitles {
		if !strings.Contains(line, title) {
			t.Fatalf("the section line lacks %q: %q", title, line)
		}
	}
}

func TestOnlyTheDetailHasSections(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	for _, screen := range []string{"go:stacks", "go:runs", "go:containers", "go:system", "go:settings"} {
		send(m, screen)
		for _, a := range m.frameSpec().Areas {
			for _, tab := range a.Tabs {
				if len(tab.Sections) > 0 {
					t.Fatalf("%s: %s > %s has sections outside the detail", screen, a.ID, tab.ID)
				}
			}
		}
	}
	send(m, "go:stacks", "enter")
	if m.area != areaDetail {
		t.Fatalf("area %s", m.area)
	}
	sections := m.frameSpec().Areas[slices.IndexFunc(m.frameSpec().Areas, func(a kittui.Area) bool { return a.ID == areaDeployment })].Tabs[0].Sections
	if len(sections) != len(detailTabs) {
		t.Fatalf("sections %v", sections)
	}
}

func TestTheDetailOfEveryEntryStandsUnderStacksWithSectionsAndEscReturns(t *testing.T) {
	entries := map[string]func(t *testing.T) (*Model, kittui.AreaID){
		"stacks": func(t *testing.T) (*Model, kittui.AreaID) {
			m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
			send(m, "enter")
			return m, areaStacks
		},
		"containers": func(t *testing.T) (*Model, kittui.AreaID) {
			m := newTestModel(t, i18n.English, containersBackend(), ctWide, ctWideRows)
			send(m, "go:containers")
			selectIn(t, m, "", "demo-stack-db-1")
			send(m, "a")
			return m, areaContainers
		},
		"runs": func(t *testing.T) (*Model, kittui.AreaID) {
			m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
			send(m, "go:runs", "home")
			for range 10 {
				if r, ok := m.selectedRun(); ok && r.stack == "demo-stack" {
					break
				}
				send(m, "down")
			}
			send(m, "a")
			return m, areaRuns
		},
		"overview": func(t *testing.T) (*Model, kittui.AreaID) {
			m := overviewModel(t, i18n.English, wideWidth, overviewRows)
			selectKey(t, m, "hint:/photo-album")
			send(m, "enter")
			return m, areaOverview
		},
	}
	for name, open := range entries {
		t.Run(name, func(t *testing.T) {
			m, from := open(t)
			if m.area != areaDetail || m.detailOrigin() != from && from != areaOverview {
				t.Fatalf("area %s, origin %s", m.area, m.detailOrigin())
			}
			wantSectionLine(t, m, tabOverview)
			send(m, "esc")
			if m.area != from {
				t.Fatalf("esc leads to %s, want %s", m.area, from)
			}
		})
	}
}

func TestTheArrowKeysStepTheSectionsAndTheSubtabsLeaveTheDetail(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	send(m, "enter", "up")
	wantZone(t, m, kittui.ZoneSections)
	for _, want := range []detailTab{tabRules, tabBackup, tabCompose, tabCheck, tabOverview} {
		send(m, "right")
		wantSectionLine(t, m, want)
		wantZone(t, m, kittui.ZoneSections)
	}
	send(m, "left")
	wantSectionLine(t, m, tabCheck)
	// The sub-tab line steps Deployment: the next page leaves the detail.
	send(m, "up")
	wantZone(t, m, kittui.ZoneSubtabs)
	send(m, "right")
	if m.area != areaChanges {
		t.Fatalf("right on the sub-tab line leads to %s", m.area)
	}
}

func TestAClickOnASectionShowsItAndAClickOnStacksClosesTheDetail(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	m.mouseOn = true
	send(m, "enter")
	clickSection(t, m, "Backup")
	wantPage(t, m, tabBackup, formBackup, false)
	wantSectionLine(t, m, tabBackup)
	wantZone(t, m, kittui.ZoneSections)
	clickSection(t, m, "Overview")
	wantSectionLine(t, m, tabOverview)
	// Stacks is the sub-tab the detail stands under: a click on it shows the list again.
	clickSubtab(t, m, "Stacks")
	if m.area != areaStacks {
		t.Fatalf("a click on Stacks leads to %s", m.area)
	}
}
