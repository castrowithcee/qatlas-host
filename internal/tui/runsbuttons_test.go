package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func runsBarIDs(m *Model) []string {
	var ids []string
	for _, a := range m.pageButtons() {
		ids = append(ids, string(a.Action))
	}
	return ids
}

func footerOf(m *Model) string {
	lines := strings.Split(m.render(), "\n")
	return strings.Join(lines[len(lines)-3:], "\n")
}

func TestRunsBarOffersOnlyWhatTheMarkedRowAllows(t *testing.T) {
	m := newSettingsModel(t, returnBackend())
	m.mouseOn = true
	send(m, "go:runs")
	if got := strings.Join(runsBarIDs(m), " "); got != "cancelrun servicelog filter" {
		t.Fatalf("bar on an active run that is no update: %q", got)
	}
	send(m, "down")
	if got := strings.Join(runsBarIDs(m), " "); got != "rollback servicelog filter" {
		t.Fatalf("bar on an update run: %q", got)
	}
	screen := m.render()
	for _, want := range []string{"[ B back to before update ]", "[ v service log ]", "[ f "} {
		if !strings.Contains(screen, want) {
			t.Fatalf("missing %q\n%s", want, screen)
		}
	}
	if f := footerOf(m); strings.Contains(f, "service log") || strings.Contains(f, "before update") {
		t.Fatalf("the footer repeats the bar\n%s", f)
	}
}

func TestRunsBarClickRunsTheKeyAction(t *testing.T) {
	m := newSettingsModel(t, returnBackend())
	m.mouseOn = true
	send(m, "go:runs", "down")
	clickOn(t, m, "[ B back to before update ]")
	contains(t, m, "Back to the state before", updateRun)
	send(m, "esc")
	m.render()
	clickOn(t, m, "[ v service log ]")
	if !m.clogShown() || !m.clog.service {
		t.Fatal("a click on the service log did not open it")
	}
}

func TestRunsBarOfTheOpenLogIsSave(t *testing.T) {
	m := newSettingsModel(t, returnBackend())
	m.mouseOn = true
	send(m, "go:runs", "enter")
	if !m.log.open {
		t.Fatal("run log is not open")
	}
	if got := strings.Join(runsBarIDs(m), " "); got != "savelog" {
		t.Fatalf("bar in the log: %q", got)
	}
	contains(t, m, "[ A save log ]")
	send(m, "esc", "v")
	if got := runsBarIDs(m); len(got) != 0 {
		t.Fatalf("bar over the service log: %v", got)
	}
}

func TestRunsBarGivesWayOnANarrowWidth(t *testing.T) {
	m := newTestModel(t, i18n.English, returnBackend(), 40, 24)
	send(m, "go:runs", "down")
	screen := m.render()
	if !strings.Contains(screen, "[ B back to before update ]") || strings.Contains(screen, "[ v ") {
		t.Fatalf("the narrow bar keeps the first action and cuts the rest\n%s", screen)
	}
	// The one-line footer has no room for the cut action; the action overview lists it.
	if f := footerOf(m); !strings.Contains(f, "k actions") {
		t.Fatalf("the footer lost the keys hint\n%s", f)
	}
	send(m, "k", "/", "s", "e", "r", "v", "i", "c", "e")
	contains(t, m, "service log")
}
