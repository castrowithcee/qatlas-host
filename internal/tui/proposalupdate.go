package tui

import (
	"context"
	"encoding/json"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// errUpdateChanged is the effect error of an update-version proposal whose binding no longer holds; the reason
// is kept in kindEffect.changed.
var errUpdateChanged = errors.New("the proposal is no longer bound to the current state")

// updateResult is what `proposal approve` prints for a proposal of the kind update-version.
type updateResult struct {
	Proposal string `json:"proposal"`
	Stack    string `json:"stack"`
	Variable string `json:"variable"`
	Version  string `json:"version"`
	Result   string `json:"result"`
}

// parseUpdateVersion reads the content of a proposal of the kind update-version; ok is false for content this
// version does not show: another shape, a stack name the service would not accept, or a missing variable or version.
func parseUpdateVersion(raw json.RawMessage) (c control.ProposalUpdateVersion, ok bool) {
	if json.Unmarshal(raw, &c) != nil {
		return c, false
	}
	return c, stackNameRe.MatchString(c.Stack) && c.Variable != "" && c.Version != ""
}

// updateKindEffect checks the binding of the proposal against the stored update state and the head of the
// repository now, and reads the release notes up to the proposed version. It only reads. A binding that no
// longer holds stops the approval, as the command would refuse it with proposal-changed.
func updateKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	c := eff.update
	list, err := b.Updates(ctx, control.UpdatesArgs{Stack: c.Stack})
	if err != nil {
		var remote *control.Error
		eff.noStack = errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack
		return err
	}
	var item *control.UpdateInfo
	if len(list.Stacks) == 1 {
		for i := range list.Stacks[0].Items {
			if list.Stacks[0].Items[i].Variable == c.Variable {
				item = &list.Stacks[0].Items[i]
			}
		}
	}
	if item == nil || item.Current != c.Base.Version {
		eff.changed = textPropUpdateChangedVersion
		return errUpdateChanged
	}
	st, err := b.Status(ctx)
	if err != nil {
		return err
	}
	if head, ok := stackHeadOf(st, c.Stack); !ok || head != c.Base.Head {
		eff.changed = textPropUpdateChangedHead
		return errUpdateChanged
	}
	eff.above = c.Version != item.Selected
	eff.changes = []approval.Change{{Path: c.Variable, Before: item.Current, After: c.Version}}
	// The notes are a help, not a condition: a failed read shows as no notes.
	if cl, err := b.Changelog(ctx, control.ChangelogArgs{Stack: c.Stack, Version: c.Version, Variable: c.Variable}); err == nil {
		for _, it := range cl.Items {
			if it.Variable == c.Variable {
				eff.notes, eff.hasNotes = it, true
			}
		}
	}
	return nil
}

// stackHeadOf is the head of the repository that holds the stack, from the status of the deploy service.
func stackHeadOf(st control.StatusResult, stack string) (string, bool) {
	for _, s := range st.Engine.Stacks {
		for _, src := range st.Engine.Sources {
			if s.Name == stack && src.ID == s.Source {
				return src.Head, src.Head != ""
			}
		}
	}
	return "", false
}

// updateContentLines is what the proposal asks for: the stack, the variable and the move.
func (m *Model) updateContentLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.update
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, proposalShort(c.Stack)), width)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropUpdateVariable, proposalShort(c.Variable)), width)...)
	return append(lines, m.wrapped(detailIndent, kittui.StyleText,
		t.Lookup(textPropUpdateMove, proposalShort(c.Base.Version), proposalShort(c.Version)), width)...)
}

// updateEffectLines is what approving would do: the warning first when the version is above the ceiling, then the
// steps and the release notes.
func (m *Model) updateEffectLines(eff *kindEffect, width int) []string {
	t := m.text
	var lines []string
	if eff.above {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropUpdateAbove), width)...)
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropUpdateStructure), width)...)
	} else {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPropUpdateWithin), width)...)
	}
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropUpdateSteps), width)...)
	n := eff.notes
	switch {
	case n.Link != "":
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropUpdateNotes, n.Link), width)...)
	case n.Source != "":
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropUpdateNotesSource, n.Source), width)...)
	default:
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPropUpdateNoNotes), width)...)
	}
	return lines
}

// askUpdateSudo asks to approve the update with its effect shown; y runs the command through sudo, which checks
// the binding again, approves the proposal for the fingerprint shown and runs the update.
func (m *Model) askUpdateSudo(eff *kindEffect, shown *proposalCtx) {
	var gen int
	m.askSudo(sudoAsk{title: textTitleProposalApprove,
		question:    m.askedWithReason(m.openReason(shown.id), m.text.Lookup(textAskProposalUpdate, kittui.Escape(proposalShort(shown.id)), kittui.Escape(proposalShort(eff.update.Stack)))),
		consequence: m.text.Lookup(textWhatProposalUpdateSudo),
		body: func(width int) []string {
			return append(m.updateContentLines(eff, width), m.updateEffectLines(eff, width)...)
		},
		args:  m.engineArgs(shown.engine, proposalApproveArgs(shown)),
		begin: func() { gen = m.beginSetting() },
		done: func(r sudoRun) tea.Cmd {
			msg := settingMsg{gen: gen, op: opProposalApply, name: shown.id}
			var res updateResult
			if r.decode(&res) && res.Proposal != "" {
				msg.res = proposalDone{res: kindApplied{eff: eff, update: res}}
			} else {
				// The proposal may be locked or failed by now, so the view reads it again.
				msg.res = proposalDone{err: sudoFailed(r.problem, r.code)}
			}
			return m.applySetting(msg)
		}})
}

// updateDone says an approved update ran.
func (m *Model) updateDone(res kindApplied, done func(text string, details ...string)) []tea.Cmd {
	u := res.update
	done(m.text.Lookup(textDonePropUpdate, kittui.Escape(proposalShort(u.Stack)), kittui.Escape(proposalShort(u.Variable)), kittui.Escape(proposalShort(u.Version))))
	return []tea.Cmd{m.reloadNow()}
}

// updateKindContent reads the content of an update-version proposal.
func updateKindContent(eff *kindEffect, content json.RawMessage) (raw []byte, ok bool) {
	if eff.update, ok = parseUpdateVersion(content); !ok {
		return nil, false
	}
	eff.stack = eff.update.Stack
	raw, _ = json.Marshal(eff.update)
	return raw, true
}
