package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestReasonCellIsCutAndNeverEmpty(t *testing.T) {
	m := newTestModel(t, i18n.English, proposalBackend(), 100, 30)
	if got := m.reasonCell(""); got != "-" {
		t.Fatalf("empty reason shows %q", got)
	}
	got := m.reasonCell(strings.Repeat("w", 100))
	if r := []rune(got); len(r) != reasonCellChars+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("cell = %q", got)
	}
}

func TestReasonOpensTheViewAndTheQuestion(t *testing.T) {
	m := proposalModel(t, i18n.English, proposalBackend(), true, 120, 40)
	send(m, "go:proposals", "enter")
	if view := m.render(); !strings.Contains(view, "why proposed: The demo stacks live in this folder") {
		t.Fatalf("the view lacks the reason:\n%s", view)
	}
	send(m, "A")
	contains(t, m, "Why proposed: “The demo stacks live in this folder")
	if got := m.askedWithReason("", "Q?"); got != "Q?" {
		t.Fatalf("question without reason = %q", got)
	}
	if got := m.askedWithReason("because", "Q?"); !strings.Contains(got, "because") || !strings.HasSuffix(got, "Q?") {
		t.Fatalf("question with reason = %q", got)
	}
}
