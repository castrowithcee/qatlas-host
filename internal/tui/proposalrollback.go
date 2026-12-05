package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// A proposal of the kind rollback names a stack and an update run. It holds no choice about the data: the person
// makes it when approving, and it lives only in the question and the call it starts.

// parseRollback reads the content of a proposal of the kind rollback into eff; ok is false for content this
// version does not show. It returns the part of the content that is listed in full: never the base the service
// bound the proposal to.
func parseRollback(eff *kindEffect, raw json.RawMessage) (listed []byte, ok bool) {
	if json.Unmarshal(raw, &eff.rollback) != nil || !stackNameRe.MatchString(eff.rollback.Stack) || eff.rollback.Run == "" {
		return nil, false
	}
	eff.stack = eff.rollback.Stack
	listed, _ = json.Marshal(control.ProposalRollbackInput{Stack: eff.rollback.Stack, Run: eff.rollback.Run})
	return listed, true
}

// rollbackKindEffect asks the service for the way back as the CLI does and compares it with what the proposal was
// bound to: another stack, run, head or version steps means it cannot be approved. It then asks whether the data
// can be restored. It only reads.
func rollbackKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	args := control.ReturnArgs{Stack: eff.rollback.Stack, Run: eff.rollback.Run, Data: control.ReturnKeepData}
	plan, err := b.ReturnCheck(ctx, args)
	if err != nil {
		var remote *control.Error
		eff.noStack = errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack
		return err
	}
	eff.plan = plan
	eff.moved = plan.Stack != eff.rollback.Stack || plan.Run != eff.rollback.Run || control.RollbackBase(plan) != eff.rollback.Base
	args.Data = control.ReturnRestoreData
	restore, err := b.ReturnCheck(ctx, args)
	eff.dataBackup, eff.noRestore = restore.Backup, err != nil
	return nil
}

// rollbackSig is what the person is shown of the way back: the steps, the head and the backup.
func (eff *kindEffect) rollbackSig() string {
	if eff.kind != control.ProposalKindRollback {
		return ""
	}
	return fmt.Sprintf("%s|%s|%s|%s|%t", eff.rollback.Run, eff.plan.Head, returnVersions(eff.plan.Steps), eff.dataBackup, eff.noRestore)
}

func (m *Model) rollbackContentLines(eff *kindEffect, width int) []string {
	t := m.text
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, eff.rollback.Stack), width)
	return append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropRollbackRun, eff.rollback.Run), width)...)
}

// rollbackStepLines is each version the return would set.
func (m *Model) rollbackStepLines(eff *kindEffect, width int) []string {
	lines := m.wrapped(detailIndent, kittui.StyleText, m.text.Lookup(textPropRollbackSteps), width)
	for _, s := range eff.plan.Steps {
		lines = append(lines, m.wrapped(detailIndent+3, kittui.StyleText, m.text.Lookup(textRollbackStep, s.Variable, s.From, s.To), width)...)
	}
	return lines
}

// rollbackEffectLines is where the stack would go back to and what the person decides on approving.
func (m *Model) rollbackEffectLines(eff *kindEffect, width int) []string {
	t := m.text
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropRollbackSentence, eff.rollback.Stack, eff.rollback.Run), width)
	lines = append(lines, m.rollbackStepLines(eff, width)...)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropRollbackPinned), width)...)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPropRollbackChoose), width)...)
	if eff.noRestore {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textPropRollbackNoRestore), width)...)
	}
	return lines
}

// rollbackDataLines explain the choices; the loss that restoring brings is marked as a warning.
func (m *Model) rollbackDataLines(eff *kindEffect, restore bool) []kittui.DialogLine {
	t := m.text
	if !restore {
		return []kittui.DialogLine{{Text: t.Lookup(textPropRollbackKeep)}}
	}
	return []kittui.DialogLine{{Text: t.Lookup(textPropRollbackRestore)}, {Text: t.Lookup(textPropRollbackLoses), Style: kittui.StyleWarn}}
}

// askRollbackData asks which data handling the approval uses. Nothing is preselected: the answer to the dialog
// is Cancel, and restoring the data is red.
func (m *Model) askRollbackData(eff *kindEffect, shown *proposalCtx) {
	if m.settingsBusy() {
		m.warn(m.text.Lookup(textActionBusy))
		return
	}
	t := m.text
	var details []kittui.DialogLine
	for _, s := range eff.plan.Steps {
		details = append(details, kittui.DialogLine{Text: t.Lookup(textRollbackStep, s.Variable, s.From, s.To)})
	}
	details = append(details, m.rollbackDataLines(eff, false)...)
	answers := []kittui.Answer{{Action: actRollbackKeep, Label: textAnswerRollbackKeepData}, {Action: actNo, Label: textAnswerCancel}}
	title := textTitleProposalApprove
	spec := kittui.DialogSpec{Title: title, Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter},
		Question:    m.askedWithReason(m.openReason(shown.id), t.Lookup(textAskProposalRollback, kittui.Escape(proposalShort(shown.id)), kittui.Escape(proposalShort(eff.stack)))),
		Consequence: t.Lookup(textWhatRollbackChoice)}
	if eff.noRestore {
		details = append(details, kittui.DialogLine{Text: t.Lookup(textPropRollbackNoRestore), Style: kittui.StyleWarn})
	} else {
		details = append(details, m.rollbackDataLines(eff, true)...)
		answers = append([]kittui.Answer{{Action: actRollbackData, Label: textAnswerRollbackRestoreData}}, answers...)
		spec.Danger = actRollbackData
	}
	spec.Details, spec.Answers = details, answers
	dialog, err := newDialog(spec, m.pageKeys(), t)
	if err != nil {
		m.failure = t.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(title), dialog: dialog, on: map[kittui.ActionID]func() tea.Cmd{
		actRollbackData: func() tea.Cmd { m.confirmProposalRollback(eff, shown, control.ReturnRestoreData); return nil },
		actRollbackKeep: func() tea.Cmd { m.confirmProposalRollback(eff, shown, control.ReturnKeepData); return nil },
	}}
}

// rollbackApproveArgs are the arguments after qhost that approve the rollback as it was shown with the data
// handling the person chose.
func rollbackApproveArgs(p *proposalCtx, data string) []string {
	flag := "--keep-data"
	if data == control.ReturnRestoreData {
		flag = "--restore-data"
	}
	return []string{"proposal", "approve", p.id, "--fingerprint", p.fingerprint, flag, "--confirm", "--output", "json"}
}

// confirmProposalRollback asks the last question for the chosen data handling; without root it shows the command.
func (m *Model) confirmProposalRollback(eff *kindEffect, shown *proposalCtx, data string) {
	t := m.text
	restore := data == control.ReturnRestoreData
	question := m.askedWithReason(m.openReason(shown.id), t.Lookup(textAskProposalRollbackRun, kittui.Escape(proposalShort(shown.id)), kittui.Escape(proposalShort(eff.stack))))
	lines := m.rollbackDataLines(eff, restore)
	if m.euid() == 0 {
		m.askLines(textTitleProposalApprove, question, t.Lookup(textWhatProposalRollback), lines, restore, func() tea.Cmd {
			ctx := m.engineCtx(shown.engine)
			return m.writeCall(opProposalApply, shown.id, func(b Backend) (any, error) {
				return approveRollbackAndRun(ctx, b, shown, eff, data)
			})
		})
		return
	}
	if m.settingsBusy() {
		m.warn(t.Lookup(textActionBusy))
		return
	}
	var gen int
	m.askSudo(sudoAsk{title: textTitleProposalApprove, question: question, consequence: t.Lookup(textWhatProposalRollbackSudo), lead: lines, danger: restore,
		args:  m.engineArgs(shown.engine, rollbackApproveArgs(shown, data)),
		begin: func() { gen = m.beginSetting() },
		done: func(r sudoRun) tea.Cmd {
			msg := settingMsg{gen: gen, op: opProposalApply, name: shown.id}
			if res, ok := decodeReturn(r); ok {
				msg.res = proposalDone{res: kindApplied{eff: eff, rollback: res.(control.ReturnRunResult)}}
			} else {
				// The proposal may be locked or failed by now, so the view reads it again.
				msg.res = proposalDone{err: sudoFailed(r.problem, r.code)}
			}
			return m.applySetting(msg)
		}})
}

// approveRollbackAndRun is the last step of approving a rollback, in one background operation: the proposal and
// the way back are read again and compared with what was shown, which also refuses a head or version steps that
// changed; then the approval is taken, the return runs with the data handling the person chose and the result
// is kept on the proposal.
func approveRollbackAndRun(ctx context.Context, b Backend, p *proposalCtx, eff *kindEffect, data string) (any, error) {
	now := loadProposal(ctx, b, nil, p.gen, p.id, true, nil)
	if now.err != nil {
		return nil, now.err
	}
	if proposalChanged(now, p) {
		return proposalRefused{now}, nil
	}
	if _, err := b.ProposalApprove(ctx, control.ProposalApproveArgs{ID: p.id, Fingerprint: p.fingerprint}); err != nil {
		return proposalDone{err: err}, nil
	}
	res, err := b.Return(ctx, control.ReturnArgs{Stack: eff.rollback.Stack, Run: eff.rollback.Run, Data: data})
	started := err == nil && (res.Result == "succeeded" || res.Result == "not-ready")
	result := control.ProposalResultArgs{ID: p.id, Fingerprint: p.fingerprint, Applied: started, Retry: control.TurnedAwayForNow(err)}
	switch {
	case err != nil:
		result.Message = failureMessage(err)
	case !started:
		result.Message = "the return did not succeed: " + res.Result
	}
	var out any = kindApplied{eff: eff, rollback: res}
	if err != nil {
		out = nil
	}
	_, resultErr := b.ProposalResult(ctx, result)
	return proposalDone{res: out, err: err, resultErr: resultErr}, nil
}
