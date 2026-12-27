package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// actionEffectText is the sentence of the effect of each action; %s is the stack.
var actionEffectText = map[string]kittui.TextID{
	control.StackActionStart:   textPropActionStart,
	control.StackActionStop:    textPropActionStop,
	control.StackActionRestart: textPropActionRestart,
	control.StackActionDeploy:  textPropActionDeploy,
	control.StackActionCancel:  textPropActionCancel,
	control.StackActionUpdate:  textPropActionUpdate,
}

// loadAction reads the content of a stack-action proposal into eff and returns it as JSON for the list of values;
// ok is false for content this version does not show: another shape, a stack name or an action the service would
// not accept.
func (eff *kindEffect) loadAction(content json.RawMessage) ([]byte, bool) {
	var c control.ProposalStackAction
	if json.Unmarshal(content, &c) != nil || !stackNameRe.MatchString(c.Stack) || actionEffectText[c.Action] == "" {
		return nil, false
	}
	eff.stackAction, eff.stack = c, c.Stack
	raw, _ := json.Marshal(c)
	return raw, true
}

// actionKindEffect checks that the stack of the proposal still exists and, for an update, which versions the stored
// update check offers now. It only reads.
func actionKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	st, err := b.Status(ctx)
	if err != nil {
		return err
	}
	engine := EngineOf(ctx)
	for _, s := range st.Engine.Stacks {
		if s.Name == eff.stack && (engine == "" || s.Engine == "" || s.Engine == engine) {
			return pendingUpdates(ctx, b, eff)
		}
	}
	eff.noStack = true
	return errors.New("the stack does not exist")
}

// pendingUpdates lists in eff the versions an update of the stack takes now, according to the stored check, as
// 'qhost stack update' takes them. An update that finds none is refused.
func pendingUpdates(ctx context.Context, b Backend, eff *kindEffect) error {
	if eff.stackAction.Action != control.StackActionUpdate {
		return nil
	}
	eff.changes = nil
	list, err := b.Updates(ctx, control.UpdatesArgs{Stack: eff.stack})
	if err != nil {
		return err
	}
	for _, su := range list.Stacks {
		for _, it := range su.Items {
			if it.Status == "update" && it.Selected != "" {
				eff.changes = append(eff.changes, approval.Change{Path: it.Variable, Before: it.Current, After: it.Selected})
			}
		}
	}
	if len(eff.changes) == 0 {
		eff.changed = textPropActionNoUpdate
		return errUpdateChanged
	}
	return nil
}

// actionContentLines is what the proposal holds, every value in full.
func (m *Model) actionContentLines(eff *kindEffect, width int) []string {
	t, a := m.text, eff.stackAction
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, eff.stack), width)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropHoldAction, a.Action), width)...)
	if a.Reason != "" {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropHoldReason, a.Reason), width)...)
	}
	return lines
}

// actionEffectLines is what approving does, in plain words; a cancel, which can roll a run back, is a warning.
func (m *Model) actionEffectLines(eff *kindEffect, width int) []string {
	style := kittui.StyleText
	if eff.stackAction.Action == control.StackActionCancel {
		style = kittui.StyleWarn
	}
	lines := m.wrapped(detailIndent, style, m.text.Lookup(actionEffectText[eff.stackAction.Action], eff.stack), width)
	for _, ch := range eff.changes {
		lines = append(lines, m.wrapped(detailIndent+3, kittui.StyleOK, fmt.Sprintf("%s: %s -> %s", ch.Path, ch.Before, ch.After), width)...)
	}
	return lines
}

// approveAction asks for the approval of an open stack-action proposal with its effect shown. Nothing changes
// until the person says yes; without root the command runs through sudo.
func (m *Model) approveAction(eff *kindEffect, shown *proposalCtx) {
	t := m.text
	question := m.askedWithReason(m.openReason(shown.id),
		t.Lookup(textAskProposalHold, kittui.Escape(proposalShort(shown.id)), eff.stackAction.Action, kittui.Escape(eff.stack)))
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

// applyAction runs the call the hand-typed command of the action makes.
func applyAction(ctx context.Context, b Backend, c control.ProposalStackAction) error {
	var err error
	switch c.Action {
	case control.StackActionStart:
		_, err = b.StackStart(ctx, c.Stack, true)
	case control.StackActionStop:
		_, err = b.StackStop(ctx, c.Stack)
	case control.StackActionRestart:
		_, err = b.StackRestart(ctx, c.Stack)
	case control.StackActionDeploy:
		_, err = b.Deploy(ctx, c.Stack)
	case control.StackActionUpdate:
		var res control.UpdateRunResult
		if res, err = b.Update(ctx, control.UpdateRunArgs{Stacks: []string{c.Stack}}); err == nil {
			err = updateRunError(res)
		}
	default:
		_, err = b.(CancelBackend).Cancel(ctx, c.Stack)
	}
	return err
}

// updateRunError is the failure of a run of updates, as 'qhost stack update' counts it: a refused stack or a step that did
// not end in place. A step that ends not-ready counts as done and holds the later ones back.
func updateRunError(res control.UpdateRunResult) error {
	for _, s := range res.Stacks {
		held := false
		failed := s.Error != ""
		for _, st := range s.Steps {
			failed = failed || !(st.Result == "succeeded" || st.Result == "not-ready" || held && st.Result == "")
			held = held || st.Result == "not-ready"
		}
		if failed {
			return errors.New("the update did not complete")
		}
	}
	return nil
}

// decodeActionApplied reads what `proposal approve` prints for a stack-action proposal.
func decodeActionApplied(r sudoRun) bool { return decodeHoldApplied(r) }
