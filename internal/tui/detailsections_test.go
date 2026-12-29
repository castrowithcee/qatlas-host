package tui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

var detailSectionTitles = []string{"Overview", "Update rules", "Backup", "Compose", "Check"}

// wantSection checks that the detail stands under Deployment > Stacks and that the sidebar shows its pages there.
func wantSection(t *testing.T, m *Model, section detailTab) {
	t.Helper()
	spec := m.frameSpec()
	if spec.ActiveArea != areaDeployment || spec.ActiveTab != kittui.TabID(areaStacks) || spec.ActiveSection != kittui.NavSectionID(section) {
		t.Fatalf("the frame marks %s > %s > %s, want deployment > stacks > %s", spec.ActiveArea, spec.ActiveTab, spec.ActiveSection, section)
	}
	for _, title := range detailSectionTitles {
		sidebarRow(t, m, title)
	}
}

func TestTheStacksHaveSectionsOnlyInTheDetail(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	for _, screen := range []string{"go:stacks", "go:runs", "go:containers", "go:system", "go:settings"} {
		send(m, screen)
		for _, a := range m.frameSpec().Areas {
			for _, tab := range a.Tabs {
				if len(tab.Sections) > 0 && tab.ID != kittui.TabID(secFirewall) {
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
			wantSection(t, m, tabOverview)
			send(m, "esc")
			if m.area != from {
				t.Fatalf("esc leads to %s, want %s", m.area, from)
			}
		})
	}
}

func TestTheSidebarLeadsThroughThePagesOfTheDetailAndOutOfIt(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	send(m, "enter", "up")
	wantZone(t, m, kittui.ZoneSidebar)
	for _, want := range []detailTab{tabRules, tabBackup, tabCompose, tabCheck} {
		send(m, "next")
		wantSection(t, m, want)
		wantZone(t, m, kittui.ZoneSidebar)
	}
	send(m, "prev")
	wantSection(t, m, tabCompose)
	// The entry below the last page of the stack is the next page of Deployment.
	send(m, "next", "next")
	if m.area != areaChanges {
		t.Fatalf("the entry below Check leads to %s", m.area)
	}
	// The entry around the pages leads back to the list.
	send(m, "go:stacks", "enter", "up", "prev")
	if m.area != areaStacks {
		t.Fatalf("the entry above Overview leads to %s", m.area)
	}
}

func TestAClickOnASectionShowsItAndAClickOnStacksClosesTheDetail(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	m.mouseOn = true
	send(m, "enter")
	clickSidebar(t, m, "Backup")
	wantPage(t, m, tabBackup, formBackup, false)
	wantSection(t, m, tabBackup)
	wantZone(t, m, kittui.ZoneSidebar)
	clickSidebar(t, m, "    Overview")
	wantSection(t, m, tabOverview)
	// Stacks is the entry the detail stands under: a click on it shows the list again.
	clickSidebar(t, m, "Stacks")
	if m.area != areaStacks {
		t.Fatalf("a click on Stacks leads to %s", m.area)
	}
}
