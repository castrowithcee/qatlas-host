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
	if got := barIDs(m); len(got) != 6 || got[0] != actContainerLogs || got[1] != actUpdate || got[2] != actCheck || got[3] != actEdit || got[4] != actBackup || got[5] != actDataDirs {
		t.Fatalf("bar without a rollback: %v", got)
	}
	m.runData = []runRow{{stack: stack, engine: m.stackEngineOf(stack), trigger: "update", result: "succeeded"}}
	if got := barIDs(m); len(got) != 7 || got[5] != actRollback || got[6] != actDataDirs {
		t.Fatalf("bar with a rollback: %v", got)
	}
	m = newTestModel(t, i18n.English, settingsBackend(), wideWidth, 40)
	send(m, "enter")
	m.runData = nil
	if got := barIDs(m); len(got) != 5 {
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

func TestUpdateInTheDetailStartsThePlanOfTheShownStack(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), wideWidth, 40)
	send(m, "enter")
	stack, _ := m.detailStack()
	if got := barIDs(m); len(got) < 2 || got[1] != actUpdate {
		t.Fatalf("update is not right after logs: %v", got)
	}
	m.mouseOn = true
	for _, click := range []bool{false, true} {
		m.modal = nil
		if click {
			clickOn(t, m, "[ U update ]")
		} else {
			send(m, "U")
		}
		if m.modal == nil || m.modal.kind != modalPreview || len(m.modal.plan.stacks) != 1 || m.modal.plan.stacks[0] != stack {
			t.Fatalf("click %v: no preview for %s: %+v", click, stack, m.modal)
		}
	}
}

func TestUpdateIsMissingFromTheDetailWithoutAnUpdate(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), wideWidth, 40)
	send(m, "enter")
	r := m.rows[m.chosen]
	r.avail = availUpToDate
	m.rows[m.chosen] = r
	for _, id := range barIDs(m) {
		if id == actUpdate {
			t.Fatal("update stands in the bar without an update")
		}
	}
	send(m, "U")
	if m.modal != nil {
		t.Fatal("U opened a plan without an update")
	}
}
