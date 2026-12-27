package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// startedModel is a model as the terminal interface opens it: the focus is still on the tab line.
func startedModel(t *testing.T, b Backend, width, height int) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, b, width, height)
	m.setZone(kittui.ZoneTabs)
	return m
}

func TestTheInterfaceStartsOnTheTabLine(t *testing.T) {
	m, err := newModel(config{backend: demoBackend(), lang: i18n.English, start: areaHost})
	if err != nil {
		t.Fatal(err)
	}
	wantZone(t, m, kittui.ZoneTabs)
	if m.area != areaSystem {
		t.Fatalf("area %s", m.area)
	}
	m = startedModel(t, demoBackend(), wideWidth, goldenRows)
	send(m, "right")
	if m.area != areaSettings || m.tabArea() != areaPlatform {
		t.Fatalf("right after the start: area %s", m.area)
	}
	wantZone(t, m, kittui.ZoneTabs)
}

func TestUpOnTheTabLineLeavesTheListAlone(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "down", "down")
	before, _ := m.list.Selected()
	m.setZone(kittui.ZoneTabs)
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)
	if after, _ := m.list.Selected(); after != before {
		t.Fatalf("up on the tab line moved the list from %s to %s", before, after)
	}
}

func TestDownAndEnterLeadFromTheTabLineIntoEveryKindOfView(t *testing.T) {
	for _, key := range []string{"down", "enter"} {
		for name, v := range map[string]struct {
			keys []string
			zone kittui.FocusZone
		}{
			"list": {nil, kittui.ZoneRows},
			// The detail of a stack, back to the tab line; its pages stand on the section line below the sub-tabs.
			"text": {[]string{"down", "down", "enter", "tab"}, kittui.ZoneDetail},
			"log":  {[]string{"go:runs"}, kittui.ZoneRows},
		} {
			m := startedModel(t, demoBackend(), wideWidth, detailRows)
			send(m, v.keys...)
			if name == "log" {
				send(m, "down", "enter", "tab") // open a run log, back to the tab line
			}
			wantZone(t, m, kittui.ZoneTabs)
			// The sub-tab line (and in the detail the section line) lies between the tab line and the content.
			send(m, key)
			wantZone(t, m, kittui.ZoneSubtabs)
			if name == "text" {
				send(m, key)
				wantZone(t, m, kittui.ZoneSections)
			}
			send(m, key)
			wantZone(t, m, v.zone)
		}
	}
}

func TestUpInTheFirstRowLeadsToTheTabLine(t *testing.T) {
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
			wantZone(t, m, kittui.ZoneSubtabs)
			send(m, "up")
			wantZone(t, m, kittui.ZoneTabs)
		})
	}
}

func TestUpInASettingsListLeadsToTheSubtabLineAndUpAgainToTheTabLine(t *testing.T) {
	m := newTestModel(t, i18n.English, settingsBackend(), wideWidth, goldenRows)
	send(m, toCreds...)
	if m.set.page != pageCreds {
		t.Fatalf("page %q", m.set.page)
	}
	wantZone(t, m, kittui.ZoneRows)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSubtabs)
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)
	if m.set.page != pageCreds {
		t.Fatalf("page %q", m.set.page)
	}
}

func TestUpInAnEmptyListLeadsToTheSubtabLine(t *testing.T) {
	b := containersBackend()
	b.containers = control.ContainerListResult{}
	m := newTestModel(t, i18n.English, b, ctWide, ctWideRows)
	send(m, "go:containers", "up")
	wantZone(t, m, kittui.ZoneSubtabs)
}

func TestUpAtTheTopOfATextLeadsToTheTabLine(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "enter")
	wantZone(t, m, kittui.ZoneDetail)
	send(m, "down")
	if offsetOf(m, &m.detail.scroll) == 0 {
		t.Fatal("the detail did not scroll")
	}
	send(m, "up")
	wantZone(t, m, kittui.ZoneDetail)
	// The pages of the detail stand on the section line between the text and the sub-tab line.
	send(m, "up")
	wantZone(t, m, kittui.ZoneSections)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSubtabs)
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)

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
	wantZone(t, m, kittui.ZoneSubtabs)
	send(m, "up")
	wantZone(t, m, kittui.ZoneTabs)
	if !m.ctv.open {
		t.Fatal("the container view closed")
	}
}

func TestUpInASettingsTextPageLeadsToTheSubtabLine(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, toSchedule...)
	wantZone(t, m, kittui.ZoneForm)
	send(m, "up")
	wantZone(t, m, kittui.ZoneSubtabs)
	if m.set.page != pageSchedule {
		t.Fatalf("page %q", m.set.page)
	}
}

func TestEscInAnAreaListLeadsToTheTabLineAndStaysInTheArea(t *testing.T) {
	for name, area := range map[string]struct {
		key  string
		area kittui.AreaID
	}{"stacks": {"go:stacks", areaStacks}, "runs": {"go:runs", areaRuns}, "containers": {"go:containers", areaContainers}, "settings": {"go:settings", areaSettings}} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, i18n.English, containersBackend(), ctWide, ctWideRows)
			send(m, area.key, "esc")
			// The sub-tab line lies between the content and the tab line.
			wantZone(t, m, kittui.ZoneSubtabs)
			send(m, "esc")
			wantZone(t, m, kittui.ZoneTabs)
			if m.area != area.area {
				t.Fatalf("area %s", m.area)
			}
			send(m, "esc")
			wantZone(t, m, kittui.ZoneTabs)
			if m.area != area.area {
				t.Fatalf("esc on the tab line: area %s", m.area)
			}
		})
	}
}

func TestEscClearsAFilterBeforeItLeadsToTheSubtabLine(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "go:runs", "/", "x", "enter")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "esc")
	wantZone(t, m, kittui.ZoneRows)
	send(m, "esc")
	wantZone(t, m, kittui.ZoneSubtabs)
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
