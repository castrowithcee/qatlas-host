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

// Tab walks the zones of a list, a text view and a log with wrap-around, and shift+tab walks back. The detail of
// a stack has its pages on the sub-tab line between the tab line and its text.
func TestTabCyclesTheZonesOfEachKindOfView(t *testing.T) {
	views := map[string]struct {
		model   func(t *testing.T) *Model
		content kittui.FocusZone
		subtabs bool
	}{
		"list": {func(t *testing.T) *Model { return newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows) }, kittui.ZoneRows, false},
		"text": {func(t *testing.T) *Model {
			m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
			send(m, "enter")
			return m
		}, kittui.ZoneDetail, true},
		"run log": {func(t *testing.T) *Model {
			m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
			send(m, "go:runs", "down", "enter")
			return m
		}, kittui.ZoneRows, false},
		"container log": {func(t *testing.T) *Model { return openAppLog(t, clogBackend()) }, kittui.ZoneRows, false},
	}
	for name, v := range views {
		t.Run(name, func(t *testing.T) {
			m := v.model(t)
			cycle := []kittui.FocusZone{v.content, kittui.ZoneTabs, v.content}
			if v.subtabs {
				cycle = []kittui.FocusZone{v.content, kittui.ZoneTabs, kittui.ZoneSubtabs, v.content}
			}
			wantZone(t, m, v.content)
			for _, z := range cycle[1:] {
				send(m, "tab")
				wantZone(t, m, z)
			}
			for i := len(cycle) - 2; i >= 0; i-- {
				send(m, "shift+tab")
				wantZone(t, m, cycle[i])
			}
		})
	}
}

func TestLeftAndRightStepThroughAllAreasWithWrapAround(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "tab")
	for _, want := range []kittui.AreaID{areaRuns, areaSettings, areaContainers, areaProposals, areaSystem, areaSecurity, areaOverview} {
		send(m, "right")
		if m.area != want {
			t.Fatalf("right: area %s, want %s", m.area, want)
		}
		wantZone(t, m, kittui.ZoneTabs)
	}
	send(m, "left")
	if m.area != areaSecurity {
		t.Fatalf("left from the first area: %s", m.area)
	}
}

func TestLeftAndRightLeaveAnOpenLog(t *testing.T) {
	m := openAppLog(t, clogBackend())
	send(m, "tab", "right")
	if m.area != areaProposals || m.clog.open {
		t.Fatalf("area %s, log open %v", m.area, m.clog.open)
	}
	m = openAppLog(t, clogBackend())
	send(m, "tab", "left")
	if m.area != areaSettings || m.clog.open {
		t.Fatalf("area %s, log open %v", m.area, m.clog.open)
	}
	// The log of a whole stack opens from the stack detail.
	m = newTestModel(t, i18n.English, clogBackend(), ctWide, ctWideRows)
	send(m, "enter", "o")
	if !m.clog.open || m.clog.stack == "" {
		t.Fatalf("no stack log: %+v", m.clog)
	}
	send(m, "tab", "right")
	if m.area != areaRuns || m.clog.open {
		t.Fatalf("area %s, log open %v", m.area, m.clog.open)
	}
}

func TestEnterAndDownInTheTabLineDoNotOpenARow(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "tab", "enter")
	if m.area != areaStacks {
		t.Fatalf("enter opened a row: area %s", m.area)
	}
	wantZone(t, m, kittui.ZoneRows)
	send(m, "tab", "down")
	wantZone(t, m, kittui.ZoneRows)
	if m.area != areaStacks {
		t.Fatalf("area %s", m.area)
	}
}

func TestDigitsLeadToTheContentZone(t *testing.T) {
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
	send(m, toSchedule[1:]...)
	if m.set.page != pageSchedule || m.set.activeList() != nil {
		t.Fatalf("page %q is not a form page", m.set.page)
	}
	wantZone(t, m, kittui.ZoneForm)
}

func TestFocusedTabLine(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	send(m, "tab")
	screen := m.render()
	checkScreen(t, screen, wideWidth, goldenRows)
	checkGolden(t, "tabs.focused.en.wide.golden", screen+"\n")
}
