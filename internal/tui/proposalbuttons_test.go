package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func proposalButtonLabels(m *Model) []tui.TextID {
	var ids []tui.TextID
	for _, a := range m.pageButtons() {
		ids = append(ids, a.Label)
	}
	return ids
}

func TestProposalActionsOfferOnlyThePossibleActionsInOrder(t *testing.T) {
	grant := grantOpen(t, grantBackend(grantContent(control.GrantActionStackRestart, "", grantReason)), true)
	if got := proposalButtonLabels(grant); len(got) != 3 || got[0] != textKeyApprove || got[1] != textKeyReject || got[2] != textKeyGrantExpiry {
		t.Fatalf("grant actions %v", got)
	}
	open := proposalOpen(t, approveBackend(), true, 0)
	if got := proposalButtonLabels(open); len(got) != 2 || got[0] != textKeyApprove || got[1] != textKeyReject {
		t.Fatalf("open proposal actions %v", got)
	}
	if got := proposalButtonLabels(proposalOpen(t, approveBackend(), true, 3)); len(got) != 0 {
		t.Fatalf("decided proposal actions %v", got)
	}
	m := proposalModel(t, i18n.English, approveBackend(), true, 120, 40)
	send(m, "go:containers")
	if got := proposalButtonLabels(m); len(got) != 0 {
		t.Fatalf("list actions %v", got)
	}
}

func TestProposalActionsShowButtonsInTheFooterAndAClickActs(t *testing.T) {
	m := grantOpen(t, grantBackend(grantContent(control.GrantActionStackRestart, "", grantReason)), true)
	m.mouseOn = true
	screen := m.render()
	for _, b := range []string{"[ y approve ]", "[ x reject ]", "[ e expiry ]"} {
		if !strings.Contains(screen, b) {
			t.Fatalf("no %s in the footer\n%s", b, screen)
		}
	}
	clickOn(t, m, "[ e expiry ]")
	if !formOpen(m) {
		t.Fatalf("a click on expiry did not open the form the key opens\n%s", m.render())
	}
	if len(m.pageButtons()) != 0 {
		t.Fatal("the actions stand over a form")
	}
}

func TestProposalFooterKeepsTheFirstOnANarrowWidth(t *testing.T) {
	m := proposalModel(t, i18n.English, grantBackend(grantContent(control.GrantActionStackRestart, "", grantReason)), true, narrowWidth, 30)
	m.prefs.FooterRows = 1
	send(m, "go:proposals", "enter")
	screen := m.render()
	if !strings.Contains(screen, "[ y approve ]") || strings.Contains(screen, "[ x reject ]") {
		t.Fatalf("a narrow footer keeps the most important action only\n%s", screen)
	}
}
