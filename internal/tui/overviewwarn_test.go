package tui

import (
	"strings"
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
	hints := m.deployHints(rows)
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
	if hints := m.deployHints(rows); len(hints) != 0 {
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

// A container near a limit is named in the overview; a stack with another warning besides keeps the general word,
// and a container without a limit, a hint, is not in the overview at all.
func TestAContainerNearALimitIsNamedInTheOverviewAndOneWithoutALimitIsNot(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := overviewModel(t, lang, wideWidth, overviewRows)
		var s snapshot
		s.check = control.StacksCheckResult{Stacks: []control.StackReport{
			{Stack: "near", Findings: []control.CheckFinding{{Stack: "near", Rule: ruleLimitNear, Severity: "warning", Cause: "container near-web-1: memory reached 900 MiB of its limit", Fix: "Raise the limit: set mem_limit: 2g in the compose file."}}},
			{Stack: "mixed", Findings: []control.CheckFinding{{Stack: "mixed", Rule: ruleLimitNear, Severity: "warning"}, {Stack: "mixed", Rule: "x", Severity: "warning"}}},
			{Stack: "free", Findings: []control.CheckFinding{{Stack: "free", Rule: "resource-limit-missing", Severity: "hint"}}},
		}}
		hints := m.deployHints(buildRows(s))
		if len(hints) != 2 {
			t.Fatalf("%v: hints %+v", lang, hints)
		}
		for _, h := range hints {
			generic := m.text.Lookup(textOvReasonWarnings)
			named := m.text.Lookup(textOvReasonLimitNear)
			if want := map[string]string{"near": named, "mixed": generic}[h.stack.name]; !strings.HasSuffix(h.word, want) {
				t.Errorf("%v: %s: word %q, want %q", lang, h.stack.name, h.word, want)
			}
		}
	}
}

func TestStackDetailShowsTheFindingNearALimitWithItsSuggestion(t *testing.T) {
	b := demoBackend()
	b.check.Stacks[2].Findings = append(b.check.Stacks[2].Findings, control.CheckFinding{Stack: "wiki", Rule: ruleLimitNear, Severity: "warning",
		Cause: "container wiki-app-1: memory reached 900 MiB of its limit of 1000 MiB (90%)", Fix: "Raise the limit: set mem_limit: 2g in the compose file."})
	m := newTestModel(t, i18n.English, b, wideWidth, 90)
	send(m, "/", "w", "i", "k", "enter", "enter")
	if screen := m.render(); !strings.Contains(screen, "resource-limit-near") || !strings.Contains(screen, "set mem_limit: 2g") {
		t.Fatalf("no finding or suggestion:\n%s", screen)
	}
}
