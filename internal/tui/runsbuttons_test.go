package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func runsButtonIDs(m *Model) []string {
	var ids []string
	for _, a := range m.pageButtons() {
		ids = append(ids, string(a.Action))
	}
	return ids
}

func TestRunsActionsOfferOnlyWhatTheMarkedRowAllows(t *testing.T) {
	m := newSettingsModel(t, returnBackend())
	m.mouseOn = true
	send(m, "go:runs")
	if got := strings.Join(runsButtonIDs(m), " "); got != "cancelrun servicelog filter" {
		t.Fatalf("actions on an active run that is no update: %q", got)
	}
	send(m, "down")
	if got := strings.Join(runsButtonIDs(m), " "); got != "rollback servicelog filter" {
		t.Fatalf("actions on an update run: %q", got)
	}
	screen := m.render()
	for _, want := range []string{" Back to before update ", " Service log ", " This stack "} {
		if !strings.Contains(screen, want) {
			t.Fatalf("missing %q\n%s", want, screen)
		}
	}
}

func TestRunsActionsClickRunsTheKeyAction(t *testing.T) {
	m := newSettingsModel(t, returnBackend())
	m.mouseOn = true
	send(m, "go:runs", "down")
	clickOn(t, m, " Back to before update ")
	contains(t, m, "Back to the state before", updateRun)
	send(m, "esc")
	m.render()
	clickOn(t, m, " Service log ")
	if !m.clogShown() || !m.clog.service {
		t.Fatal("a click on the service log did not open it")
	}
}

func TestRunsActionsOfTheOpenLogIsSave(t *testing.T) {
	m := newSettingsModel(t, returnBackend())
	m.mouseOn = true
	send(m, "go:runs", "enter")
	if !m.log.open {
		t.Fatal("run log is not open")
	}
	if got := strings.Join(runsButtonIDs(m), " "); got != "savelog" {
		t.Fatalf("actions in the log: %q", got)
	}
	contains(t, m, " Save log ")
	send(m, "esc", "l")
	if got := runsButtonIDs(m); len(got) != 0 {
		t.Fatalf("actions over the service log: %v", got)
	}
}

func TestRunsBarWrapsOnANarrowWidth(t *testing.T) {
	m := newTestModel(t, i18n.English, returnBackend(), 54, 24)
	send(m, "go:runs", "down")
	if f := barText(m); !strings.Contains(f, "Back to before update") || !strings.Contains(f, "Service log") || !strings.Contains(f, "Actions") {
		t.Fatalf("the narrow bar lost an action\n%s", m.render())
	}
}
