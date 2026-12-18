package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func buttonIDs(m *Model) []kittui.ActionID {
	var ids []kittui.ActionID
	for _, a := range m.pageButtons() {
		ids = append(ids, a.Action)
	}
	return ids
}

func TestTheDetailBarOffersOnlyPossibleActionsInOrder(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), wideWidth, 40)
	send(m, "enter")
	stack, _ := m.detailStack()
	m.runData = nil
	if got := buttonIDs(m); len(got) != 5 || got[0] != actContainerLogs || got[1] != actUpdate || got[2] != actDataDirs || got[3] != actRemoveSettings || got[4] != actCheck {
		t.Fatalf("bar without a rollback: %v", got)
	}
	m.runData = []runRow{{stack: stack, engine: m.stackEngineOf(stack), trigger: "update", result: "succeeded"}}
	if got := buttonIDs(m); len(got) != 6 || got[2] != actRollback || got[3] != actDataDirs {
		t.Fatalf("bar with a rollback: %v", got)
	}
	m = newTestModel(t, i18n.English, settingsBackend(), wideWidth, 40)
	send(m, "enter")
	m.runData = nil
	if got := buttonIDs(m); len(got) != 4 {
		t.Fatalf("bar without a finding: %v", got)
	}
	send(m, "e")
	if got := buttonIDs(m); len(got) != 0 {
		t.Fatalf("bar over a form: %v", got)
	}
}

func TestTheDetailBarIsNotRepeatedInTheFooterAndAClickRunsTheAction(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), wideWidth, 40)
	send(m, "enter")
	m.mouseOn = true
	screen := m.render()
	if !strings.Contains(screen, "[ s clear settings ]") {
		t.Fatalf("the bar lacks the removal of the settings\n%s", screen)
	}
	lines := strings.Split(screen, "\n")
	if strings.Contains(strings.Join(lines[len(lines)-3:], "\n"), "clear settings") {
		t.Fatalf("the footer repeats an action of the bar\n%s", screen)
	}
	clickOn(t, m, "[ s clear settings ]")
	if m.modal == nil {
		t.Fatal("a click on the removal did not ask")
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
	if !strings.Contains(screen, "log ]") {
		t.Fatalf("the narrow bar lost the important ones\n%s", screen)
	}
}

func TestUpdateInTheDetailStartsThePlanOfTheShownStack(t *testing.T) {
	m := newTestModel(t, i18n.English, dataDirBackend(), wideWidth, 40)
	send(m, "enter")
	stack, _ := m.detailStack()
	if got := buttonIDs(m); len(got) < 2 || got[1] != actUpdate {
		t.Fatalf("update is not right after logs: %v", got)
	}
	m.mouseOn = true
	for _, click := range []bool{false, true} {
		m.modal = nil
		if click {
			clickOn(t, m, "[ u update ]")
		} else {
			send(m, "u")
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
	for _, id := range buttonIDs(m) {
		if id == actUpdate {
			t.Fatal("update stands in the bar without an update")
		}
	}
	send(m, "u")
	if m.modal != nil {
		t.Fatal("u opened a plan without an update")
	}
}
