package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func systemBarIDs(m *Model) []kittui.ActionID {
	var ids []kittui.ActionID
	for _, a := range m.systemBarActions() {
		ids = append(ids, a.Action)
	}
	return ids
}

func TestSystemPagesBarOnlyTheActionsThatGoForTheRow(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	if got, want := systemBarIDs(m), []kittui.ActionID{actAdd, actEdit, actRemove}; !slices.Equal(got, want) {
		t.Fatalf("users: %v, want %v", got, want)
	}
	if b := m.systemBarActions(); b[2].Kind != kittui.ButtonDanger {
		t.Errorf("delete is not a danger button")
	}
	m.setZone(kittui.ZoneSubtabs)
	send(m, "right", "down")
	if got, want := systemBarIDs(m), []kittui.ActionID{actAdd, actEdit, actRename, actRemove}; !slices.Equal(got, want) {
		t.Fatalf("groups: %v, want %v", got, want)
	}

	m, _ = systemModel(t, i18n.English, wideWidth, 40)
	toProposalsPage(t, m, demoHostProposals(t))
	markProposal(t, m, propDocker)
	if got, want := systemBarIDs(m), []kittui.ActionID{actApprove, actReject}; !slices.Equal(got, want) {
		t.Fatalf("open proposal: %v, want %v", got, want)
	}
	markProposal(t, m, propLock)
	if got := systemBarIDs(m); len(got) != 0 {
		t.Fatalf("closed proposal: %v, want none", got)
	}

	m, f = systemModel(t, i18n.English, wideWidth, 40)
	toChangesPage(t, m)
	if got := systemBarIDs(m); len(got) != 0 {
		t.Fatalf("unread journal: %v, want none", got)
	}
	readChanges(t, m, f)
	if got, want := systemBarIDs(m), []kittui.ActionID{actEnter}; !slices.Equal(got, want) {
		t.Fatalf("changes: %v, want %v", got, want)
	}

	m, _ = systemModel(t, i18n.English, wideWidth, 40)
	m.hostLog = demoHostLog()
	toLogPage(t, m)
	if got, want := systemBarIDs(m), []kittui.ActionID{actSaveLog}; !slices.Equal(got, want) {
		t.Fatalf("log: %v, want %v", got, want)
	}
}

func TestSystemBarHoldsNothingWhileAFormOrASearchTakesTheKeys(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	send(m, "/")
	if got := m.barActions(); len(got) != 0 {
		t.Fatalf("search: %v, want none", got)
	}
	send(m, "esc", "n")
	if !formOpen(m) || len(m.barActions()) != 0 {
		t.Fatalf("form open %v, bar %v, want a form and no bar", formOpen(m), m.barActions())
	}
}

func TestSystemBarShowsKeysClicksRunThemAndTheFooterDoesNotRepeatThem(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.mouseOn = true
	screen := m.render()
	for _, want := range []string{"[ n new user ]", "[ e change ]", "[ d delete ]"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the bar lacks %q\n%s", want, screen)
		}
	}
	lines := strings.Split(screen, "\n")
	if foot := strings.Join(lines[len(lines)-3:], "\n"); strings.Contains(foot, "new user") || strings.Contains(foot, "delete") {
		t.Fatalf("the footer repeats an action of the bar\n%s", screen)
	}
	clickOn(t, m, "[ n new user ]")
	if !formOpen(m) {
		t.Fatalf("a click on New did not open the form the key opens\n%s", m.render())
	}

	m, f := systemModel(t, i18n.English, wideWidth, 40)
	m.mouseOn = true
	toChangesPage(t, m)
	readChanges(t, m, f)
	clickOn(t, m, "undo ]")
	if m.modal == nil {
		t.Fatalf("a click on Undo did not ask the question enter asks\n%s", m.render())
	}
}

func TestSystemBarGivesWayFromTheLeftAtNarrowWidth(t *testing.T) {
	m, _ := systemModel(t, i18n.English, 40, 40)
	m.setZone(kittui.ZoneSubtabs)
	send(m, "right", "down")
	if len(m.systemBarActions()) != 4 {
		t.Fatal("the group has no four actions")
	}
	screen := m.render()
	if !strings.Contains(screen, "[ n new group ]") {
		t.Fatalf("the first action does not stay\n%s", screen)
	}
	if strings.Contains(screen, "[ d delete ]") {
		t.Fatalf("the last action did not give way\n%s", screen)
	}
}
