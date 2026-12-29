package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func wantZone(t *testing.T, m *Model, want kittui.FocusZone) {
	t.Helper()
	if got := m.focus(); got != want {
		t.Fatalf("zone %s, want %s", got, want)
	}
}

// Tab walks between the content of a list, a text view and a log and the sidebar with wrap-around, and shift+tab walks
// back.
func TestTabCyclesTheZonesOfEachKindOfView(t *testing.T) {
	views := map[string]struct {
		model   func(t *testing.T) *Model
		content kittui.FocusZone
	}{
		"list": {func(t *testing.T) *Model { return newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows) }, kittui.ZoneRows},
		"text": {func(t *testing.T) *Model {
			m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
			send(m, "enter")
			return m
		}, kittui.ZoneDetail},
		"run log": {func(t *testing.T) *Model {
			m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
			send(m, "go:runs", "down", "enter")
			return m
		}, kittui.ZoneRows},
		"container log": {func(t *testing.T) *Model { return openAppLog(t, clogBackend()) }, kittui.ZoneRows},
	}
	for name, v := range views {
		t.Run(name, func(t *testing.T) {
			m := v.model(t)
			for _, key := range []string{"tab", "shift+tab"} {
				wantZone(t, m, v.content)
				send(m, key)
				wantZone(t, m, kittui.ZoneSidebar)
				send(m, key)
			}
		})
	}
}

func TestTheSidebarLeavesAnOpenLog(t *testing.T) {
	m := openAppLog(t, clogBackend())
	send(m, "tab", "next")
	if m.area != areaProposals || m.clog.open {
		t.Fatalf("area %s, log open %v", m.area, m.clog.open)
	}
	// The log of a whole stack opens from the stack detail.
	m = newTestModel(t, i18n.English, clogBackend(), ctWide, ctWideRows)
	send(m, "enter", "l")
	if !m.clog.open || m.clog.stack == "" {
		t.Fatalf("no stack log: %+v", m.clog)
	}
	send(m, "tab", "home", "enter")
	if m.tabArea() != areaOverview || m.clog.open {
		t.Fatalf("area %s, log open %v", m.tabArea(), m.clog.open)
	}
}

func TestEnterAndDownOnTheSidebarDoNotOpenARow(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "tab", "enter")
	if m.area != areaStacks {
		t.Fatalf("enter opened a row: area %s", m.area)
	}
	wantZone(t, m, kittui.ZoneRows)
	send(m, "tab", "down", "down")
	wantZone(t, m, kittui.ZoneSidebar)
	if m.area != areaStacks {
		t.Fatalf("area %s", m.area)
	}
}

func TestOpeningAnAreaLeadsToTheContentZone(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	send(m, "tab", "go:runs")
	if m.area != areaRuns {
		t.Fatalf("area %s", m.area)
	}
	wantZone(t, m, kittui.ZoneRows)
	send(m, "tab", "go:stacks")
	wantZone(t, m, kittui.ZoneRows)
}

func TestTabStaysTheFieldKeyInForms(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	send(m, "enter", "n")
	if m.set.form == nil {
		t.Fatal("no form")
	}
	before := m.area
	send(m, "tab")
	if m.area != before || m.set.form == nil {
		t.Fatalf("tab left the form: area %s", m.area)
	}
	if got := m.zones(); len(got) != 1 || got[0] != kittui.ZoneForm {
		t.Fatalf("zones %v", got)
	}
}

func TestTabIsTextInASearch(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "/", "tab")
	wantZone(t, m, kittui.ZoneRows)
}

func TestSettingsSchedulePageIsAFormZone(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "go:settings")
	wantZone(t, m, kittui.ZoneForm)
	send(m, toSchedule...)
	if m.set.page != pageSchedule || m.set.activeList() != nil {
		t.Fatalf("page %q is not a form page", m.set.page)
	}
	wantZone(t, m, kittui.ZoneForm)
}

func TestFocusedSidebar(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "tab")
	screen := m.render()
	checkScreen(t, screen, wideWidth, goldenRows)
	checkGolden(t, "sidebar.focused.en.wide.golden", screen+"\n")
}
