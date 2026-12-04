package tui

import (
	"context"
	"encoding/json"
	"errors"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// parseHold reads the content of a proposal of the kind stack-hold; ok is false for content this version does not
// show: another shape, a stack name or an action the service would not accept.
func parseHold(raw json.RawMessage) (control.ProposalStackHold, bool) {
	var h control.ProposalStackHold
	if json.Unmarshal(raw, &h) != nil {
		return h, false
	}
	return h, stackNameRe.MatchString(h.Stack) && holdEffectText[h.Action] != ""
}

// loadHold reads the content of a stack-hold proposal into eff and returns it as JSON for the list of values.
func (eff *kindEffect) loadHold(content json.RawMessage) ([]byte, bool) {
	var ok bool
	if eff.stackHold, ok = parseHold(content); !ok {
		return nil, false
	}
	eff.stack = eff.stackHold.Stack
	raw, _ := json.Marshal(eff.stackHold)
	return raw, true
}

// holdKindEffect reads the stack and compares the mark with the state the proposal was submitted for: a stack
// that is gone or a mark that changed since cannot be approved. For resume it keeps the pause to show its reason.
// It only reads.
func holdKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	st, err := b.Status(ctx)
	if err != nil {
		return err
	}
	engine := EngineOf(ctx)
	for _, s := range st.Engine.Stacks {
		if s.Name != eff.stack || engine != "" && s.Engine != "" && s.Engine != engine {
			continue
		}
		eff.moved = control.HoldBase(eff.stackHold.Action, s) != eff.stackHold.Base
		eff.pause = s.Paused
		return nil
	}
	eff.noStack = true
	return errors.New("the stack does not exist")
}

// holdEffectText is the sentence of the effect of each action; %s is the stack.
var holdEffectText = map[string]kittui.TextID{
	control.HoldActionPause:   textPropHoldPause,
	control.HoldActionUnpause: textPropHoldUnpause,
	control.HoldActionPin:     textPropHoldPin,
	control.HoldActionUnpin:   textPropHoldUnpin,
	control.HoldActionResume:  textPropHoldResume,
}

// holdContentLines is what the proposal holds, every value in full.
func (m *Model) holdContentLines(eff *kindEffect, width int) []string {
	t, h := m.text, eff.stackHold
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, eff.stack), width)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropHoldAction, h.Action), width)...)
	if h.Reason != "" {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropHoldReason, h.Reason), width)...)
	}
	return lines
}

// holdEffectLines is what approving does, in plain words; for resume the reason of the pause comes with it.
func (m *Model) holdEffectLines(eff *kindEffect, width int) []string {
	t := m.text
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(holdEffectText[eff.stackHold.Action], eff.stack), width)
	if p := eff.pause; p != nil && eff.stackHold.Action == control.HoldActionResume {
		reason := p.Reason
		if reason == "" {
			reason = t.Lookup(textNoValue)
		}
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropHoldPaused, reason, p.Run), width)...)
	}
	return lines
}

// approveHold asks for the approval of an open stack-hold proposal with its effect shown. Nothing changes until
// the person says yes; without root the command runs through sudo.
func (m *Model) approveHold(eff *kindEffect, shown *proposalCtx) {
	t := m.text
	question := m.askedWithReason(m.openReason(shown.id),
		t.Lookup(textAskProposalHold, kittui.Escape(proposalShort(shown.id)), eff.stackHold.Action, kittui.Escape(eff.stack)))
	if m.euid() != 0 {
		m.askKindSudo(eff, shown, question, textWhatProposalHoldSudo, nil)
		return
	}
	body := func(width int) []string { return m.kindEffectLines(eff, width) }
	m.askSheet(textTitleProposalApprove, question, t.Lookup(textWhatProposalHold), body,
		[]kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}},
		func() tea.Cmd {
			ctx := m.engineCtx(shown.engine)
			return m.writeCall(opProposalApply, shown.id, func(b Backend) (any, error) {
				return approveKindAndApply(ctx, b, shown, eff)
			})
		})
}

// applyHold runs the call the hand-typed command of the action makes.
func applyHold(ctx context.Context, b Backend, c control.ProposalStackHold) error {
	var err error
	switch c.Action {
	case control.HoldActionPause:
		_, err = b.Pause(ctx, c.Stack)
	case control.HoldActionUnpause:
		_, err = b.Unpause(ctx, c.Stack)
	case control.HoldActionPin:
		_, err = b.Pin(ctx, c.Stack)
	case control.HoldActionUnpin:
		_, err = b.Unpin(ctx, c.Stack)
	default:
		_, err = b.Resume(ctx, c.Stack)
	}
	return err
}

// decodeHoldApplied reads what `proposal approve` prints for a stack-hold proposal.
func decodeHoldApplied(r sudoRun) bool {
	var v struct {
		Stack  string `json:"stack"`
		Action string `json:"action"`
	}
	return r.decode(&v) && v.Stack != "" && v.Action != ""
}
