package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

func TestTheCardsOfAStackVanishWithTheirCauseAndTheKeysForAllVersionsLeaveThem(t *testing.T) {
	b := dataDirBackend()
	b.stacks.Stacks[0].BlockedPorts = []int{8080}
	m := newSettingsModel(t, b)
	send(m, "enter")
	const dirs, ports = "The stack is missing data directories.", "The firewall blocks ports of the stack."
	contains(t, m, dirs, ports, "D creates them")
	s := flat(m.render())
	if strings.Contains(s, "does not let it through") {
		t.Fatalf("the second card is not folded:\n%s", m.render())
	}
	send(m, "*")
	if strings.Contains(flat(m.render()), "does not let it through") {
		t.Fatalf("the key for all versions unfolded a card:\n%s", m.render())
	}
	send(m, "-")
	contains(t, m, "D creates them")

	m.rows[m.chosen] = func() stackRow { r := m.rows[m.chosen]; r.blocked = nil; return r }()
	if strings.Contains(flat(m.render()), ports) {
		t.Fatalf("the card stays without its cause:\n%s", m.render())
	}
}

func TestAFailedBackupIsACardAboveTheListOnASmallScreen(t *testing.T) {
	m, _ := regularModel(t, i18n.German, 80, 24, regularFailed())
	s := flat(m.render())
	for _, want := range []string{"Das letzte Backup ist gescheitert.", "Die wöchentliche Prüfung des Backups ist gescheitert."} {
		if !strings.Contains(s, want) {
			t.Errorf("the page lacks %q:\n%s", want, m.render())
		}
	}
}

func TestTheCardsOfATextPageLeaveItItsRowsOnASmallScreen(t *testing.T) {
	m, _ := systemModel(t, i18n.English, 80, 24)
	var cards []tuiparts.Card
	for _, id := range []string{"a", "b", "c", "d"} {
		cards = append(cards, m.pageCard(id, kittui.NoticeWarning, textCardStale, strings.Repeat("A long line of text. ", 12)))
	}
	const height = 14
	var left int
	m.newCardDrawing()
	view := m.cardsOver(nil, cards, 80, height, func(rows int) string { left = rows; return "the text of the page" })
	if left < minListRows || !strings.Contains(view, "the text of the page") {
		t.Fatalf("the page has %d rows:\n%s", left, view)
	}
}
