package tui

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// errNothingToApply is the effect error of a stack-promote or stack-datadir proposal with nothing to do now; the
// reason is kept in kindEffect.changed.
var errNothingToApply = errors.New("there is nothing to apply now")

// stackKindEffect is what the preview of a stack-promote or stack-datadir proposal found.
type stackKindEffect struct {
	promote control.ProposalStackPromote
	check   control.PromoteCheckResult
	datadir control.ProposalStackDatadir
	dirs    []control.DirInfo
	// owner is the owner the directories get: the one of the proposal or the one every directory proposes.
	owner string
}

// stackKindWords is the name of the proposal kinds stack-action, stack-promote, stack-datadir and those of a handover.
var stackKindWords = map[string]kittui.TextID{
	control.ProposalKindStackAction:  textPropKindAction,
	control.ProposalKindStackPromote: textPropKindPromote,
	control.ProposalKindStackDatadir: textPropKindDatadir,

	control.ProposalKindStackHandoverExport: textPropKindHandoverExport,
	control.ProposalKindStackHandoverImport: textPropKindHandoverImport,
	control.ProposalKindStackHandoverRemove: textPropKindHandoverRemove,

	control.ProposalKindStationDevice:  textPropKindDevice,
	control.ProposalKindStationProfile: textPropKindOffer,
}

// loadPromote reads the content of a stack-promote proposal into eff and returns it as JSON for the list of values;
// ok is false for content this version does not show.
func (eff *kindEffect) loadPromote(content json.RawMessage) ([]byte, bool) {
	var c control.ProposalStackPromote
	if json.Unmarshal(content, &c) != nil || !stackNameRe.MatchString(c.Stack) || !stackNameRe.MatchString(c.Source) || c.Stack == c.Source {
		return nil, false
	}
	eff.stackKind.promote, eff.stack = c, c.Stack
	raw, _ := json.Marshal(c)
	return raw, true
}

// promoteKindEffect reads the source and asks the service of the target which versions a promotion would set now.
// The versions and the commit of the source go into the changes, so the effect that was shown fixes them. It only reads.
func promoteKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	pb, ok := b.(PromoteBackend)
	if !ok {
		return errors.New("promotions are not available")
	}
	c := &eff.stackKind
	src, err := pb.PromoteSource(ctx, c.promote.Source)
	if err != nil {
		return err
	}
	if c.check, err = pb.PromoteCheck(ctx, control.PromoteArgs{Stack: c.promote.Stack, Source: src}); err != nil {
		var remote *control.Error
		eff.noStack = errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack
		return err
	}
	if len(c.check.Steps) == 0 {
		eff.changed = textPropPromoteNothing
		return errNothingToApply
	}
	eff.changes = []approval.Change{{Path: "source commit", After: c.check.SourceCommit}}
	for _, s := range c.check.Steps {
		eff.changes = append(eff.changes, approval.Change{Path: s.Variable, Before: s.From, After: s.To})
	}
	return nil
}

// promoteContentLines is what the proposal holds, every value in full.
func (m *Model) promoteContentLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.stackKind.promote
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, eff.stack), width)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropPromoteSource, c.Source), width)...)
	if c.Reason != "" {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropHoldReason, c.Reason), width)...)
	}
	return lines
}

// promoteEffectLines is what approving does in plain words: the source commit the versions are read at, each
// version, what the source's state means for it and what the run does to the stack.
func (m *Model) promoteEffectLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.stackKind
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropPromoteCommit, c.check.SourceCommit, c.promote.Source), width)
	for _, s := range c.check.Steps {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textRollbackStep, s.Variable, s.From, s.To), width)...)
	}
	for _, s := range c.check.Skipped {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPropPromoteSkipped, s.Variable, s.Reason), width)...)
	}
	if o := c.check.Observe; o != nil {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPromoteObserve, o.Until.In(m.loc).Format(lastRunLayout)), width)...)
	}
	if !c.check.Compare {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPromoteNoCompare), width)...)
	}
	return append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropPromoteEffect, eff.stack), width)...)
}

// approveStackKind asks for the approval of an open stack-action, stack-promote or stack-datadir proposal, or of
// one that proposes a single command of a service; false for another kind.
func (m *Model) approveStackKind(eff *kindEffect, shown *proposalCtx) bool {
	switch eff.kind {
	case control.ProposalKindStackAction:
		m.approveAction(eff, shown)
	case control.ProposalKindStackPromote:
		m.approvePromote(eff, shown)
	case control.ProposalKindStackDatadir:
		m.approveDatadir(eff, shown)
	default:
		if !isServiceCmdKind(eff.kind) {
			return false
		}
		m.askServiceCmdSudo(eff, shown)
	}
	return true
}

// approvePromote asks for the approval of an open stack-promote proposal with its effect shown; y runs the command
// through sudo, which reads the source again and refuses when its commit is not the one shown.
func (m *Model) approvePromote(eff *kindEffect, shown *proposalCtx) {
	c := eff.stackKind.promote
	question := m.askedWithReason(m.openReason(shown.id),
		m.text.Lookup(textAskProposalPromote, kittui.Escape(proposalShort(shown.id)), kittui.Escape(c.Source), kittui.Escape(c.Stack)))
	m.askKindSudo(eff, shown, question, textWhatProposalPromoteSudo, nil)
}
