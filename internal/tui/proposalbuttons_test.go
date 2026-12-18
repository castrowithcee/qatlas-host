package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func proposalBarLabels(m *Model) []tui.TextID {
	var ids []tui.TextID
	for _, a := range m.pageButtons() {
		ids = append(ids, a.Label)
	}
	return ids
}

func TestProposalBarOffersOnlyThePossibleActionsInOrder(t *testing.T) {
	grant := grantOpen(t, grantBackend(grantContent(control.GrantActionStackRestart, "", grantReason)), true)
	if got := proposalBarLabels(grant); len(got) != 3 || got[0] != textKeyApprove || got[1] != textKeyReject || got[2] != textKeyGrantExpiry {
		t.Fatalf("grant bar %v", got)
	}
	open := proposalOpen(t, approveBackend(), true, 0)
	if got := proposalBarLabels(open); len(got) != 2 || got[0] != textKeyApprove || got[1] != textKeyReject {
		t.Fatalf("open proposal bar %v", got)
	}
	if got := proposalBarLabels(proposalOpen(t, approveBackend(), true, 3)); len(got) != 0 {
		t.Fatalf("decided proposal bar %v", got)
	}
	m := proposalModel(t, i18n.English, approveBackend(), true, 120, 40)
	send(m, "go:containers")
	if got := proposalBarLabels(m); len(got) != 0 {
		t.Fatalf("list bar %v", got)
	}
}

func TestProposalBarShowsButtonsWithoutRepeatingThemInTheFooterAndAClickActs(t *testing.T) {
	m := grantOpen(t, grantBackend(grantContent(control.GrantActionStackRestart, "", grantReason)), true)
	m.mouseOn = true
	screen := m.render()
	for _, b := range []string{"[ A approve ]", "[ N reject ]", "[ e expiry ]"} {
		if !strings.Contains(screen, b) {
			t.Fatalf("no %s in the bar\n%s", b, screen)
		}
	}
	lines := strings.Split(screen, "\n")
	if foot := strings.Join(lines[len(lines)-3:], "\n"); strings.Contains(foot, "approve") || strings.Contains(foot, "reject") || strings.Contains(foot, "expiry") {
		t.Fatalf("the footer repeats an action of the bar\n%s", foot)
	}
	clickOn(t, m, "[ e expiry ]")
	if !formOpen(m) {
		t.Fatalf("a click on expiry did not open the form the key opens\n%s", m.render())
	}
	if len(m.pageButtons()) != 0 {
		t.Fatal("the bar stands over a form")
	}
}

func TestProposalBarCutsFromTheLeftOnANarrowWidth(t *testing.T) {
	m := proposalModel(t, i18n.German, grantBackend(grantContent(control.GrantActionStackRestart, "", grantReason)), true, 40, 30)
	send(m, "go:proposals", "enter")
	screen := m.render()
	if !strings.Contains(screen, "[ A freigeben ]") || strings.Contains(screen, "[ e Ablauf ]") {
		t.Fatalf("a narrow bar keeps the most important action only\n%s", screen)
	}
}
