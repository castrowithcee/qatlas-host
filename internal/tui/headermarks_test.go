package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// markModel shows every state of the header, with changes in the first folders of the host.
func markModel(t *testing.T, folders int) *Model {
	t.Helper()
	b := changesBackend()
	b.status.Engine.PollError = "the remote cannot be reached"
	b.status.Window = &control.WindowResult{Open: true}
	if folders == 2 {
		b.status.Engine.Sources = append(b.status.Engine.Sources, control.SourceStatus{ID: "srv-local-example", Path: localDir, Kind: control.SourceKindLocal})
		b.changes[localDir] = []control.SourceChange{{Path: "demo/.env", Kind: control.ChangeModified, Stack: "demo"}}
	}
	m := newTestModel(t, i18n.English, b, 160, 40)
	m.mouseOn = true
	return m
}

func TestAClickOnAStateOfTheHeaderOpensItsPage(t *testing.T) {
	for _, tc := range []struct {
		mark    string
		folders int
		tab     kittui.TabID
		changes bool
	}{
		{"repository poll failed", 1, kittui.TabID(areaStacks), false},
		{"uncommitted", 1, kittui.TabID(areaStacks), true},
		{"uncommitted", 2, kittui.TabID(areaStacks), false},
		{"Maintenance active", 1, kittui.TabID(pageWindow), false},
	} {
		m := markModel(t, tc.folders)
		// The header has no room for every state, so only the one to click stays.
		if tc.mark != "repository poll failed" {
			m.snap.status.Engine.PollError = ""
		}
		if !strings.HasPrefix(tc.mark, "Maintenance") {
			m.snap.status.Window = nil
		}
		drain(m, m.enterArea(areaHost))
		clickOn(t, m, tc.mark)
		if m.tabArea() != areaDeployment || m.activeTab() != tc.tab || (m.shownChanges() != nil) != tc.changes {
			t.Errorf("%s with %d folders: shows %s %s, changes %v", tc.mark, tc.folders, m.tabArea(), m.activeTab(), m.shownChanges() != nil)
		}
	}
}

func TestEveryStateOfTheHeaderTakesAClick(t *testing.T) {
	m := markModel(t, 1)
	m.rel.version, m.loading = "v1.2.3", true
	marks := m.marks()
	if len(marks) != 5 {
		t.Fatalf("marks = %+v", marks)
	}
	for _, k := range marks {
		if k.Action == "" && k.Text != "v1.2.3" {
			t.Errorf("%q takes no click", k.Text)
		}
	}
}
