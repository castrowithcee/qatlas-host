package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// startedModel is a model as the terminal interface opens it: the focus is still on the sidebar.
func startedModel(t *testing.T, b Backend, width, height int) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, b, width, height)
	m.setZone(kittui.ZoneSidebar)
	return m
}

func TestTheInterfaceStartsOnTheSidebar(t *testing.T) {
	m, err := newModel(config{backend: demoBackend(), lang: i18n.English, start: areaHost})
	if err != nil {
		t.Fatal(err)
	}
	wantZone(t, m, kittui.ZoneSidebar)
	if m.area != areaSystem {
		t.Fatalf("area %s", m.area)
	}
	m = startedModel(t, demoBackend(), wideWidth, goldenRows)
	send(m, "next")
	if m.area != areaChanges || m.tabArea() != areaDeployment {
		t.Fatalf("the entry below the first page: area %s", m.area)
	}
	wantZone(t, m, kittui.ZoneSidebar)
}

func TestTheArrowsOnTheSidebarLeaveTheListAlone(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "down", "down")
	before, _ := m.list.Selected()
	m.setZone(kittui.ZoneSidebar)
	send(m, "up", "down", "down", "home", "end")
	wantZone(t, m, kittui.ZoneSidebar)
	if after, _ := m.list.Selected(); after != before || m.area != areaStacks {
		t.Fatalf("the arrows moved the list from %s to %s in %s", before, after, m.area)
	}
}

// Enter on the page shown leads into every kind of view, as tab does.
func TestEnterAndTabLeadFromTheSidebarIntoEveryKindOfView(t *testing.T) {
	for _, key := range []string{"enter", "tab"} {
		for name, v := range map[string]struct {
			keys []string
			zone kittui.FocusZone
		}{
			"list":    {nil, kittui.ZoneRows},
			"text":    {[]string{"tab", "enter"}, kittui.ZoneDetail},
			"log":     {[]string{"go:runs", "enter"}, kittui.ZoneRows},
			"section": {[]string{"tab:security/firewall"}, kittui.ZoneRows},
			"form":    {[]string{"tab:platform/general"}, kittui.ZoneForm},
		} {
			t.Run(name+"."+key, func(t *testing.T) {
				m := startedModel(t, demoBackend(), wideWidth, detailRows)
				send(m, v.keys...)
				m.setZone(kittui.ZoneSidebar)
				area, tab := m.area, m.activeTab()
				send(m, key)
				wantZone(t, m, v.zone)
				if m.area != area || m.activeTab() != tab {
					t.Fatalf("%s left %s/%s for %s/%s", key, area, tab, m.area, m.activeTab())
				}
			})
		}
	}
}

func TestUpInTheFirstRowLeadsToTheSidebar(t *testing.T) {
	for name, keys := range map[string][]string{
		"stacks":     {"go:stacks"},
		"runs":       {"go:runs"},
		"containers": {"go:containers"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, i18n.English, containersBackend(), ctWide, ctWideRows)
			send(m, keys...)
			wantZone(t, m, kittui.ZoneRows)
			send(m, "down")
			wantZone(t, m, kittui.ZoneRows)
			send(m, "up")
			wantZone(t, m, kittui.ZoneRows) // only the cursor moved
			// The Containers list has group rows above the first container.
			for i := 0; i < 3 && m.focus() == kittui.ZoneRows; i++ {
				send(m, "up")
			}
			wantZone(t, m, kittui.ZoneSidebar)
		})
	}
}

func TestUpInASettingsListLeadsToTheSidebar(t *testing.T) {
	m := newTestModel(t, i18n.English, settingsBackend(), wideWidth, goldenRows)
	send(m, toCreds...)
	wantZone(t, m, kittui.ZoneRows)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSidebar)
	if m.set.page != pageCreds {
		t.Fatalf("page %q", m.set.page)
	}
}

func TestUpInAnEmptyListLeadsToTheSidebar(t *testing.T) {
	b := containersBackend()
	b.containers = control.ContainerListResult{}
	m := newTestModel(t, i18n.English, b, ctWide, ctWideRows)
	send(m, "go:containers", "up")
	wantZone(t, m, kittui.ZoneSidebar)
}

func TestUpAtTheTopOfATextLeadsToTheSidebar(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "enter")
	wantZone(t, m, kittui.ZoneDetail)
	send(m, "down")
	if offsetOf(m, &m.detail.scroll) == 0 {
		t.Fatal("the detail did not scroll")
	}
	send(m, "up")
	wantZone(t, m, kittui.ZoneDetail)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSidebar)

	m = newTestModel(t, i18n.English, containersBackend(), ctWide, goldenRows)
	send(m, "go:containers", "enter")
	if !m.ctv.open {
		t.Fatal("no container view")
	}
	send(m, "down")
	if offsetOf(m, &m.ctv.scroll) == 0 {
		t.Fatal("the view did not scroll")
	}
	send(m, "up")
	wantZone(t, m, kittui.ZoneDetail)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSidebar)
	if !m.ctv.open {
		t.Fatal("the container view closed")
	}
}

func TestUpInASettingsFormPageLeadsToTheSidebar(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, toSchedule...)
	wantZone(t, m, kittui.ZoneForm)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSidebar)
	if m.set.page != pageSchedule {
		t.Fatalf("page %q", m.set.page)
	}
}

func TestEscInAnAreaListLeadsToTheSidebarAndStaysInTheArea(t *testing.T) {
	for name, area := range map[string]struct {
		key  string
		area kittui.AreaID
	}{"stacks": {"go:stacks", areaStacks}, "runs": {"go:runs", areaRuns}, "containers": {"go:containers", areaContainers}, "settings": {"go:settings", areaSettings}} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, i18n.English, containersBackend(), ctWide, ctWideRows)
			send(m, area.key)
			for range 2 { // esc on the sidebar does nothing more
				send(m, "esc")
				wantZone(t, m, kittui.ZoneSidebar)
				if m.area != area.area {
					t.Fatalf("area %s", m.area)
				}
			}
		})
	}
}

func TestEscClearsAFilterBeforeItLeadsToTheSidebar(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "go:runs", "/", "x", "enter")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "esc")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "esc")
	wantZone(t, m, kittui.ZoneSidebar)
	if m.area != areaRuns {
		t.Fatalf("area %s", m.area)
	}
}

func TestDrillDownLevelsKeepTheirEsc(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "enter", "esc")
	if m.area != areaStacks {
		t.Fatalf("detail: area %s", m.area)
	}
	send(m, "go:runs", "enter")
	if !m.log.open {
		t.Fatal("no run log")
	}
	send(m, "up")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "esc")
	if m.log.open || m.area != areaRuns {
		t.Fatalf("log open %v, area %s", m.log.open, m.area)
	}
}
