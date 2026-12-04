package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestFindingsCountStacksWithWarningsOnce(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	rows := []stackRow{
		{name: "a-warn", warnings: 2},
		{name: "b-both", errors: 1, warnings: 1},
		{name: "c-local", uncommitted: true},
		{name: "d-notready", lastResult: "not-ready"},
		{name: "e-clean"},
	}
	for _, c := range m.overviewCards(rows, true) {
		if c.key == "findings" && c.value != "4" {
			t.Errorf("findings = %s, want 4", c.value)
		}
	}
	hints := m.overviewHints(rows)
	sign := m.styles.Glyph(kittui.GlyphWarning) + " "
	want := []struct{ name, word string }{
		{"b-both", "findings"}, {"a-warn", sign + "warnings"}, {"c-local", sign + "uncommitted"}, {"d-notready", sign + "not ready"},
	}
	if len(hints) != len(want) {
		t.Fatalf("hints: %+v", hints)
	}
	for i, w := range want {
		if hints[i].stack.name != w.name || hints[i].word != w.word {
			t.Errorf("hint %d = %s %q, want %s %q", i, hints[i].stack.name, hints[i].word, w.name, w.word)
		}
	}
}

func TestAHintOfTheCheckIsNoWarning(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	var s snapshot
	s.check = control.StacksCheckResult{Stacks: []control.StackReport{
		{Stack: "a", Findings: []control.CheckFinding{{Stack: "a", Rule: "no-content-check", Severity: "hint"}}},
	}}
	rows := buildRows(s)
	for _, c := range m.overviewCards(rows, true) {
		if c.key == "findings" && c.value != "0" {
			t.Errorf("findings = %s, want 0", c.value)
		}
	}
	if hints := m.overviewHints(rows); len(hints) != 0 {
		t.Errorf("hints: %+v", hints)
	}
}

func TestEnterOnAWarningOpensTheStackDetail(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	// The demo stack carries a check warning and no error.
	selectKey(t, m, "hint:/demo-stack")
	send(m, "enter")
	if m.area != areaDetail || m.rows[m.chosen].name != "demo-stack" {
		t.Fatalf("area %s, detail of %s", m.area, m.rows[m.chosen].name)
	}
}
