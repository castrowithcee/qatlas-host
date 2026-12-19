package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func systemButtonIDs(m *Model) []kittui.ActionID {
	var ids []kittui.ActionID
	for _, a := range m.systemButtons() {
		ids = append(ids, a.Action)
	}
	return ids
}

func TestSystemPagesOfferOnlyTheActionsThatGoForTheRow(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	if got, want := systemButtonIDs(m), []kittui.ActionID{actAdd, actEdit, actRemove}; !slices.Equal(got, want) {
		t.Fatalf("users: %v, want %v", got, want)
	}
	if b := m.systemButtons(); b[2].Button != kittui.ButtonDanger {
		t.Errorf("delete is not a danger button")
	}
	m.setZone(kittui.ZoneSubtabs)
	send(m, "right", "down")
	if got, want := systemButtonIDs(m), []kittui.ActionID{actAdd, actEdit, actRename, actRemove}; !slices.Equal(got, want) {
		t.Fatalf("groups: %v, want %v", got, want)
	}

	m, _ = systemModel(t, i18n.English, wideWidth, 40)
	toProposalsPage(t, m, demoHostProposals(t))
	markProposal(t, m, propDocker)
	if got, want := systemButtonIDs(m), []kittui.ActionID{actApprove, actReject}; !slices.Equal(got, want) {
		t.Fatalf("open proposal: %v, want %v", got, want)
	}
	markProposal(t, m, propLock)
	if got := systemButtonIDs(m); len(got) != 0 {
		t.Fatalf("closed proposal: %v, want none", got)
	}

	m, f = systemModel(t, i18n.English, wideWidth, 40)
	toChangesPage(t, m)
	if got := systemButtonIDs(m); len(got) != 0 {
		t.Fatalf("unread journal: %v, want none", got)
	}
	readChanges(t, m, f)
	if got, want := systemButtonIDs(m), []kittui.ActionID{actEnter}; !slices.Equal(got, want) {
		t.Fatalf("changes: %v, want %v", got, want)
	}

	m, _ = systemModel(t, i18n.English, wideWidth, 40)
	m.hostLog = demoHostLog()
	toLogPage(t, m)
	if got, want := systemButtonIDs(m), []kittui.ActionID{actSaveLog}; !slices.Equal(got, want) {
		t.Fatalf("log: %v, want %v", got, want)
	}
}

func TestSystemActionsHoldNothingWhileAFormOrASearchTakesTheKeys(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	send(m, "/")
	if got := m.pageButtons(); len(got) != 0 {
		t.Fatalf("search: %v, want none", got)
	}
	send(m, "esc", "n")
	if !formOpen(m) || len(m.pageButtons()) != 0 {
		t.Fatalf("form open %v, actions %v, want a form and no footer", formOpen(m), m.pageButtons())
	}
}

func TestSystemActionsShowKeysClicksRunThem(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.mouseOn = true
	screen := m.render()
	for _, want := range []string{"[ n new user ]", "[ e/enter change ]", "[ d delete ]"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the footer lacks %q\n%s", want, screen)
		}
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

func TestSystemFooterGivesWayAtNarrowWidth(t *testing.T) {
	m, _ := systemModel(t, i18n.English, 40, 40)
	m.setZone(kittui.ZoneSubtabs)
	send(m, "right", "down")
	if len(m.systemButtons()) != 4 {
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
