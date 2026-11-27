package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func barIDs(m *Model) []kittui.ActionID {
	var ids []kittui.ActionID
	for _, a := range m.barActions() {
		ids = append(ids, a.Action)
	}
	return ids
}

func TestTheDetailBarOffersOnlyPossibleActionsInOrder(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), wideWidth, 40)
	send(m, "enter")
	stack, _ := m.detailStack()
	m.runData = nil
	if got := barIDs(m); len(got) != 4 || got[0] != actContainerLogs || got[1] != actEdit || got[2] != actBackup || got[3] != actDataDirs {
		t.Fatalf("bar without a rollback: %v", got)
	}
	m.runData = []runRow{{stack: stack, engine: m.stackEngineOf(stack), trigger: "update", result: "succeeded"}}
	if got := barIDs(m); len(got) != 5 || got[3] != actRollback || got[4] != actDataDirs {
		t.Fatalf("bar with a rollback: %v", got)
	}
	m = newTestModel(t, i18n.English, settingsBackend(), wideWidth, 40)
	send(m, "enter")
	m.runData = nil
	if got := barIDs(m); len(got) != 3 {
		t.Fatalf("bar without a finding: %v", got)
	}
	send(m, "e")
	if got := barIDs(m); len(got) != 0 {
		t.Fatalf("bar over a form: %v", got)
	}
}

func TestTheDetailBarIsNotRepeatedInTheFooterAndAClickRunsTheAction(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), wideWidth, 40)
	send(m, "enter")
	m.mouseOn = true
	screen := m.render()
	if !strings.Contains(screen, "[ e update rules ]") {
		t.Fatalf("the bar lacks update rules\n%s", screen)
	}
	lines := strings.Split(screen, "\n")
	if strings.Contains(strings.Join(lines[len(lines)-3:], "\n"), "update rules") {
		t.Fatalf("the footer repeats an action of the bar\n%s", screen)
	}
	clickOn(t, m, "[ b backup ]")
	if m.render() == screen {
		t.Fatal("a click on Backup changed nothing")
	}
}

func TestTheDetailBarShortensOnANarrowWidth(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), 50, 40)
	send(m, "enter")
	m.mouseOn = true
	screen := m.render()
	if strings.Contains(screen, "data dirs ]") && strings.Contains(screen, "log ]") {
		t.Fatalf("the narrow bar keeps every button\n%s", screen)
	}
	if !strings.Contains(screen, "update rules") && !strings.Contains(screen, "backup") {
		t.Fatalf("the narrow bar lost the important ones\n%s", screen)
	}
}
