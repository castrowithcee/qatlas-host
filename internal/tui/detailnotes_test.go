package tui

import (
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// notesBackend has a component with a long newest and a short older release, the older one with control characters.
func notesBackend() *fakeBackend {
	b := demoBackend()
	var long strings.Builder
	for i := 1; i <= 80; i++ {
		long.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	b.changelogs["demo-stack"] = control.ChangelogResult{Stack: "demo-stack", Checked: at(30, 3, 5), Items: []control.ChangelogInfo{{
		Variable: "APP_VERSION", Current: "1.4.2", Target: "1.5.0",
		Releases: []control.ChangelogRelease{
			{Version: "1.5.0", Body: long.String() + "the last line"},
			{Version: "1.4.3", Name: "bad\x1b[31m\nname", Body: "older text \x1b[2J"},
		}}}}
	return b
}

// notesDetail is the detail of demo-stack, high enough to show the whole page.
func notesDetail(t *testing.T) *Model {
	t.Helper()
	m := newTestModel(t, i18n.English, notesBackend(), wideWidth, 400)
	send(m, "enter")
	return m
}

func TestOnlyTheNewestVersionOfTheDetailIsOpenAndItsTextIsWhole(t *testing.T) {
	m := notesDetail(t)
	contains(t, m, "line 80", "the last line", "1.4.3")
	screen := m.render()
	if strings.Contains(screen, "older text") {
		t.Fatalf("an older version is open:\n%s", screen)
	}
	if strings.Contains(screen, "\x1b[2J") || strings.Contains(screen, "bad\x1b[31m") {
		t.Fatal("control characters of the notes reach the screen")
	}
}

func TestAVersionFoldsByKeyAndClickAndStaysSoAfterAReload(t *testing.T) {
	m := notesDetail(t)
	send(m, "down", "down", "enter")
	contains(t, m, "older text")
	send(m, "R")
	contains(t, m, "older text", "the last line")
	send(m, "esc", "enter")
	contains(t, m, "older text")
	m.mouseOn = true
	m.render()
	clickOn(t, m, "1.4.3")
	if screen := m.render(); strings.Contains(screen, "older text") {
		t.Fatalf("a click did not fold the version:\n%s", screen)
	}
}

func TestEveryVersionFoldsAndUnfoldsAtOnce(t *testing.T) {
	m := notesDetail(t)
	send(m, "*")
	contains(t, m, "older text", "the last line")
	send(m, "-")
	if screen := m.render(); strings.Contains(screen, "older text") || strings.Contains(screen, "the last line") {
		t.Fatalf("not every version is folded:\n%s", screen)
	}
}

func TestDownReachesAVersionInALowViewAndFoldsIt(t *testing.T) {
	m := newTestModel(t, i18n.English, notesBackend(), wideWidth, 30)
	send(m, "enter")
	for range 200 {
		if m.detail.marks.Current(m.detail.scroll) >= 0 {
			break
		}
		send(m, "down")
	}
	if m.detail.marks.Current(m.detail.scroll) != 0 {
		t.Fatalf("no version is marked in sight:\n%s", m.render())
	}
	send(m, "enter")
	for id, fold := range m.detail.folds {
		if m.detail.marks.Marked(id) && fold.Open() {
			t.Fatal("enter did not fold the marked version")
		}
	}
	contains(t, m, "1.5.0", "1.4.3")
}
