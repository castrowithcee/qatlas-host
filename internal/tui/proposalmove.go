package tui

import (
	"encoding/json"
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// moveWebPorts are the host ports through which other stacks are usually reached.
var moveWebPorts = []int{80, 443}

// loadMoveContent reads the content of a source-move proposal into eff; false when it is not one.
func loadMoveContent(raw json.RawMessage, eff *kindEffect) bool {
	return json.Unmarshal(raw, &eff.move) == nil && eff.move.Path != "" && eff.move.Into != "" && eff.move.Stack != ""
}

// moveContentLines is what the proposal holds, in full and wrapped, never cut.
func (m *Model) moveContentLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.move
	var lines []string
	for _, l := range []string{t.Lookup(textPropMoveFieldStack, c.Stack), t.Lookup(textPropMoveFolder, c.Path),
		t.Lookup(textPropMoveSource, c.Into), t.Lookup(textPropMoveTarget, c.Target)} {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, l, width)...)
	}
	return lines
}

// moveEffectLines says in plain words which stack moves, that it is stopped for a short time and, when it
// publishes port 80 or 443, that other stacks may not be reachable meanwhile.
func (m *Model) moveEffectLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.move
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropMoveWhat, c.Stack, c.Path, c.Into, c.Target), width)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropMoveDown), width)...)
	if slices.ContainsFunc(c.Ports, func(p int) bool { return slices.Contains(moveWebPorts, p) }) {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropMoveReach), width)...)
	}
	return lines
}

// askMoveSudo asks to approve the move; y runs sudo qhost proposal approve with the fingerprint shown, which
// works the preview out again and moves the project.
func (m *Model) askMoveSudo(eff *kindEffect, shown *proposalCtx) {
	question := m.askedWithReason(m.pv.info.Reason, m.text.Lookup(textAskProposalMove, kittui.Escape(proposalShort(shown.id)), kittui.Escape(proposalShort(eff.move.Stack))))
	m.askKindSudo(eff, shown, question, textWhatProposalMove, nil)
}

// decodeMoveApplied reads what `proposal approve` prints for a move that ended moved.
func decodeMoveApplied(r sudoRun) bool {
	var v struct {
		Moved bool `json:"moved"`
	}
	return r.decode(&v) && v.Moved
}
