package controlview

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The page before the start compares what the ticked stacks take with what the target has. It stops nothing; the move
// begins only with the answer yes of its question.

// openPreview asks the station about the move of the ticked stacks to the host of the row id.
func (m *View) openPreview(id kittui.ItemID) tea.Cmd {
	u := m.mv
	h, ok := u.hosts[id]
	if !ok {
		return nil
	}
	if why := m.hostRefusal(h); why != "" {
		m.Warn(why)
		return nil
	}
	u.target, u.preview = h.Name, nil
	m.showMove(u, movePagePreview)
	return m.readPreview()
}

// readPreview reads the comparison off the event loop.
func (m *View) readPreview() tea.Cmd {
	u, p := m.mv, m.mover()
	if p == nil || u.loading {
		return nil
	}
	u.loading = true
	gen, args, ctx := u.gen, u.args(), m.Ctx()
	return func() tea.Msg {
		res, err := p.ControlMovePreview(ctx, args)
		return m.Then(func() tea.Cmd {
			if !m.current(gen) {
				return nil
			}
			u.loading, u.err = false, err
			if err == nil {
				u.preview = &res
			}
			return nil
		})
	}
}

func (u *moveUI) args() control.ControlMovePreviewArgs {
	return control.ControlMovePreviewArgs{Source: u.source, Target: u.target, Stacks: u.ticked}
}

// canStart says both hosts can take part and nothing is being started.
func (m *View) canStart() bool {
	u := m.mv
	return u != nil && u.preview != nil && !u.starting && u.preview.Source.Reason == "" && u.preview.Target.Reason == ""
}

// askMoveStart asks before the move begins.
func (m *View) askMoveStart() tea.Cmd {
	if !m.canStart() {
		return nil
	}
	t, u := m.Text(), m.mv
	lead := make([]kittui.DialogLine, len(u.ticked))
	for i, s := range u.ticked {
		lead[i] = kittui.DialogLine{Text: stackLabel(s.Stack, s.SourceEngine)}
	}
	m.Confirm(Question{Title: textTitleCtlMoveStart, Text: t.Lookup(textAskMoveStart, len(u.ticked), kittui.Escape(u.source), kittui.Escape(u.target)),
		Consequence: t.Lookup(textMoveStartNote), Lead: lead, Answer: textAnswerMoveStart}, m.startMove)
	return nil
}

// startMove begins the move; the progress shows as soon as the station keeps it.
func (m *View) startMove() tea.Cmd {
	u, p := m.mv, m.mover()
	if p == nil || !m.canStart() {
		return nil
	}
	u.starting = true
	args, ctx, gen := u.args(), m.Ctx(), u.gen
	return func() tea.Msg {
		res, err := p.ControlMoveStart(ctx, args)
		return m.Then(func() tea.Cmd { return m.moveStarted(gen, res, err) })
	}
}

func (m *View) moveStarted(gen int, res control.ControlMove, err error) tea.Cmd {
	here := m.current(gen)
	if here {
		m.mv.starting = false
	}
	if err != nil {
		why, next := m.ctlFailure(err)
		m.Notice(m.Text().Lookup(textMoveStartFailed), []kittui.DialogLine{{Text: why, Style: kittui.StyleWarn}, {Text: next, Style: kittui.StyleHint}})
		return nil
	}
	cmd := m.learnMove(res)
	if !here {
		return cmd
	}
	m.showMove(&moveUI{source: res.Source, target: res.Target, id: res.ID}, movePageProgress)
	return tea.Batch(cmd, m.followNow(res.ID))
}

// previewLines is the whole comparison.
func (m *View) previewLines(width int) []string {
	t, u := m.Text(), m.mv
	out := m.moveTitle(t.Lookup(textMovePreviewTitle, len(u.ticked), kittui.Escape(u.source), kittui.Escape(u.target)), width)
	switch {
	case u.err != nil:
		why, next := m.ctlFailure(u.err)
		out = m.say(out, detailMargin, kittui.StyleFail, why, width)
		return m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textCtlNextStep, next), width)
	case u.preview == nil:
		return m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textMoveComparing), width)
	}
	p := u.preview
	refused := false
	for _, h := range []control.ControlMoveHost{p.Source, p.Target} {
		if why := m.hostReason(h); why != "" {
			refused = true
			out = m.say(out, detailMargin, kittui.StyleWarn, kittui.Escape(h.Host)+": "+why, width)
		}
	}
	if refused {
		out = m.say(out, detailMargin, kittui.StyleText, t.Lookup(textMoveCannotStart), width)
	}
	out = m.previewStacks(out, p.Stacks, width)
	out = m.previewFindings(out, control.MoveConflict, textHeadMoveConflicts, p.Findings, width)
	out = m.previewFindings(out, control.MoveInfo, textHeadMoveNotes, p.Findings, width)
	if len(p.Fits) > 0 {
		out = m.section(out, textHeadMoveFits, width)
		for _, f := range p.Fits {
			out = m.say(out, detailIndent, kittui.StyleOK, m.fitText(f), width)
		}
	}
	if !refused {
		out = m.say(append(out, ""), detailMargin, kittui.StyleHint, t.Lookup(textMoveNotBlocking), width)
	}
	return out
}

// previewStacks is what stands against each stack.
func (m *View) previewStacks(out []string, stacks []control.ControlMoveStackView, w int) []string {
	t := m.Text()
	out = m.section(out, textHeadMoveStacks, w)
	for _, s := range stacks {
		state, tone := t.Lookup(textMoveNoBlock), kittui.StyleOK
		switch {
		case s.Problem != "":
			state, tone = m.problemText(s.Problem), kittui.StyleWarn
		case s.Data == nil:
			state, tone = t.Lookup(textMoveStackSilent), kittui.StyleWarn
		case s.Blocked():
			state, tone = t.Lookup(textMoveBlocked), kittui.StyleFail
		}
		out = m.say(out, detailIndent, tone, stackLabel(s.Stack, s.SourceEngine)+": "+state, w)
		out = m.stackFindings(out, s.Data, w)
	}
	return out
}

// stackFindings lists the blocks, the unchecked parts and the warnings of a stack.
func (m *View) stackFindings(out []string, d *control.StationMoveStack, w int) []string {
	if d == nil {
		return out
	}
	t := m.Text()
	for _, code := range d.Blocks {
		out = m.say(out, detailIndent+2, kittui.StyleFail, t.Lookup(textMoveBlockLine, m.issueText(code)), w)
	}
	for _, u := range d.Unchecked {
		id, tone := textMoveUncheckedLine, kittui.StyleHint
		if u.Blocker {
			id, tone = textMoveUncheckedBlock, kittui.StyleWarn
		}
		out = m.say(out, detailIndent+2, tone, t.Lookup(id, m.uncheckedText(u.What)), w)
	}
	var warnings []string
	for _, code := range d.Warnings {
		warnings = append(warnings, m.issueText(code))
	}
	if len(warnings) > 0 {
		out = m.say(out, detailIndent+2, kittui.StyleHint, t.Lookup(textMoveWarnLine, strings.Join(warnings, ", ")), w)
	}
	return out
}

func (m *View) previewFindings(out []string, level string, head kittui.TextID, all []control.MoveFinding, w int) []string {
	t, shown := m.Text(), false
	tone := kittui.StyleText
	if level == control.MoveConflict {
		tone = kittui.StyleWarn
	}
	for _, f := range all {
		if f.Level != level {
			continue
		}
		if !shown {
			out, shown = m.section(out, head, w), true
		}
		out = m.say(out, detailIndent, tone, m.findingText(f.MoveText), w)
		out = m.say(out, detailIndent+2, kittui.StyleHint, t.Lookup(textMoveBasis, m.basisText(f.Basis)), w)
	}
	return out
}
