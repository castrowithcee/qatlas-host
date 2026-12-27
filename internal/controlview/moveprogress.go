package controlview

import (
	"cmp"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The progress of one move: each stack with its step, the approval it waits for, its result, and what is left to do
// outside of qhost. A move is cancelled after a question that says what happens to each stack.

// progressLines is the whole progress of the shown move.
func (m *View) progressLines(width int) []string {
	t, u := m.Text(), m.mv
	out := m.moveTitle(t.Lookup(textMoveProgressTitle, kittui.Escape(u.source), kittui.Escape(u.target)), width)
	f := m.follows[u.id]
	if f == nil {
		return m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textMoveReading), width)
	}
	move := f.move
	moved, open := moveCounts(move)
	out = m.say(out, detailMargin, kittui.StyleText, t.Lookup(textMoveSummary, m.moveStateWord(move.State),
		move.Started.In(m.Loc()).Format(lastRunLayout), moved, len(move.Stacks), open), width)
	if move.State != control.MoveOver && !move.Background {
		out = m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textMoveOnlyWhileOpen), width)
	}
	if f.err != nil {
		why, _ := m.ctlFailure(f.err)
		out = m.say(out, detailMargin, kittui.StyleFail, why, width)
	}
	for _, s := range move.Stacks {
		out = m.progressStack(append(out, ""), move, s, width)
	}
	return m.progressTodos(out, move, width)
}

// side is the name of the host of a side of a move, the word for a host where it names none.
func (m *View) side(move control.ControlMove, side string) string {
	switch side {
	case control.HandoverSource:
		return kittui.Escape(move.Source)
	case control.HandoverTarget:
		return kittui.Escape(move.Target)
	}
	return m.Text().Lookup(textMoveAHost)
}

// stepLine is the step or the result of a stack in words with its tone.
func (m *View) stepLine(move control.ControlMove, s control.ControlMoveProgress) (string, kittui.TextStyle) {
	hosts := []any{kittui.Escape(move.Source), kittui.Escape(move.Target)}
	words, tone := m.codeText(moveStepTexts, "step", s.Step, kittui.Escape(s.Step), hosts...), kittui.StyleText
	switch {
	case s.Result != "":
		words = m.codeText(moveResultTexts, "result", s.Result, kittui.Escape(s.Result), hosts...)
		tone = map[string]kittui.TextStyle{control.MoveResultMoved: kittui.StyleOK, control.MoveResultDecide: kittui.StyleFail}[s.Result]
		tone = cmp.Or(tone, kittui.StyleWarn)
	case strings.HasPrefix(s.Step, "approve-"):
		tone = kittui.StyleWarn
	case s.Step == control.MoveStepWaiting:
		tone = kittui.StyleHint
	}
	if s.Step == control.MoveStepTransfer && s.Received > 0 && s.Size > 0 {
		words += m.Text().Lookup(textMovePercent, s.Received*100/s.Size)
	}
	return words, tone
}

func (m *View) progressStack(out []string, move control.ControlMove, s control.ControlMoveProgress, w int) []string {
	t := m.Text()
	words, tone := m.stepLine(move, s)
	out = m.say(out, detailMargin, tone, stackLabel(s.Stack, s.SourceEngine)+": "+words, w)
	if s.Reason != "" && s.Result != control.MoveResultNotBegun {
		out = m.say(out, detailIndent, kittui.StyleText, m.codeText(moveReasonTexts, "reason", s.Reason, kittui.Escape(s.Reason), m.side(move, s.ReasonOn)), w)
	}
	var codes []string
	for _, c := range s.Blocks {
		codes = append(codes, m.issueText(c))
	}
	if s.ReasonCode != "" {
		codes = append(codes, kittui.Escape(s.ReasonCode))
	}
	if len(codes) > 0 {
		out = m.say(out, detailIndent, kittui.StyleHint, strings.Join(codes, ", "), w)
	}
	if s.Kept {
		out = m.say(out, detailIndent, kittui.StyleWarn, t.Lookup(textMoveKept, kittui.Escape(move.Source)), w)
	}
	if s.Code != "" || s.Message != "" {
		out = m.say(out, detailIndent, kittui.StyleWarn, t.Lookup(textMoveRetry, m.retryWhy(s)), w)
	}
	if s.Broken {
		out = m.say(out, detailIndent, kittui.StyleHint, t.Lookup(textMoveBroken), w)
	}
	return m.progressApproval(out, move, s, w)
}

// retryWhy is why the last try did not succeed: the words of a known code, else the message of the answer.
func (m *View) retryWhy(s control.ControlMoveProgress) string {
	if _, known := ctlReasons[s.Code]; known {
		why, _ := m.ctlFailure(&control.Error{Code: s.Code, Message: s.Message})
		return why
	}
	return kittui.Escape(cmp.Or(s.Message, s.Code))
}

// progressApproval says which approval is missing where, with what to compare before it, or how to find a stack.
func (m *View) progressApproval(out []string, move control.ControlMove, s control.ControlMoveProgress, w int) []string {
	t := m.Text()
	source, target := kittui.Escape(move.Source), kittui.Escape(move.Target)
	compare := func(id kittui.TextID, host, value string) {
		out = m.say(out, detailIndent, kittui.StyleText, t.Lookup(id, host), w)
		out = m.say(out, detailIndent+2, kittui.StyleTitle, kittui.Escape(value), w)
	}
	if s.Result == control.MoveResultDecide {
		out = m.say(out, detailIndent, kittui.StyleWarn, t.Lookup(textMoveDecide, source, target), w)
		if s.Handover != "" {
			out = m.say(out, detailIndent, kittui.StyleHint, t.Lookup(textMoveHandover, kittui.Escape(s.Handover)), w)
		}
		return out
	}
	if s.Result != "" {
		return out
	}
	switch s.Step {
	case control.MoveStepApproveExport:
		out = m.say(out, detailIndent, kittui.StyleText, t.Lookup(textMoveApprove, source), w)
		compare(textMoveFingerprint, target, s.Fingerprint)
		out = m.say(out, detailIndent, kittui.StyleHint, t.Lookup(textMoveStandsStill), w)
	case control.MoveStepApproveImport:
		out = m.say(out, detailIndent, kittui.StyleText, t.Lookup(textMoveApprove, target), w)
		compare(textMoveChecksum, source, s.SHA256)
	case control.MoveStepApproveRemoval:
		out = m.say(out, detailIndent, kittui.StyleText, t.Lookup(textMoveApprove, source), w)
		out = m.say(out, detailIndent, kittui.StyleHint, t.Lookup(textMoveRemovalNote), w)
	}
	return out
}

// progressTodos is what is left to do by hand for the stacks that moved.
func (m *View) progressTodos(out []string, move control.ControlMove, w int) []string {
	shown := false
	for _, s := range move.Stacks {
		for _, todo := range s.Todo {
			if !shown {
				out, shown = m.section(out, textHeadMoveTodo, w), true
			}
			out = m.say(out, detailIndent, kittui.StyleText, stackLabel(s.Stack, s.SourceEngine)+": "+m.todoText(move, todo), w)
		}
	}
	return out
}

func (m *View) todoText(move control.ControlMove, todo control.MoveTodo) string {
	values := kittui.Escape(strings.Join(todo.Values, ", "))
	fallback := kittui.Escape(todo.Code) + ": " + values
	switch todo.Code {
	case control.MoveTodoDNS:
		return m.codeText(moveTodoTexts, "todo", todo.Code, fallback, values)
	case control.MoveTodoPorts:
		return m.codeText(moveTodoTexts, "todo", todo.Code, fallback, kittui.Escape(move.Source), kittui.Escape(move.Target), values)
	}
	return m.codeText(moveTodoTexts, "todo", todo.Code, fallback, values, kittui.Escape(move.Source))
}

// askMoveCancel asks before the move is cancelled and says what becomes of the current, the moved and the open stacks.
func (m *View) askMoveCancel() tea.Cmd {
	t, u := m.Text(), m.mv
	f := m.follows[u.id]
	if f == nil || f.move.State != control.MoveRunning {
		return nil
	}
	move := f.move
	source, target := kittui.Escape(move.Source), kittui.Escape(move.Target)
	var lead []kittui.DialogLine
	moved, waiting := 0, 0
	current := false
	for _, s := range move.Stacks {
		switch {
		case s.Result == control.MoveResultMoved:
			moved++
		case s.Result != "":
		case !current:
			current = true
			id, args := textMoveCancelBack, []any{stackLabel(s.Stack, s.SourceEngine), source}
			if s.Step == control.MoveStepImport || s.Step == control.MoveStepApproveRemoval || s.Step == control.MoveStepRemoval {
				id, args = textMoveCancelOn, []any{stackLabel(s.Stack, s.SourceEngine), target}
			}
			lead = append(lead, kittui.DialogLine{Text: t.Lookup(id, args...)})
		default:
			waiting++
		}
	}
	lead = append(lead, kittui.DialogLine{Text: t.Lookup(textMoveCancelMoved, moved, target)},
		kittui.DialogLine{Text: t.Lookup(textMoveCancelOpen, waiting, source)})
	m.Confirm(Question{Title: textTitleCtlMoveCancel, Text: t.Lookup(textAskMoveCancel, source, target),
		Consequence: t.Lookup(textMoveCancelNote), Lead: lead, Answer: textAnswerMoveCancel},
		func() tea.Cmd { return m.cancelMove(u.id) })
	return nil
}

func (m *View) cancelMove(id string) tea.Cmd {
	p := m.mover()
	if p == nil {
		return nil
	}
	ctx := m.Ctx()
	return func() tea.Msg {
		res, err := p.ControlMoveCancel(ctx, id)
		return m.Then(func() tea.Cmd {
			if err != nil {
				why, next := m.ctlFailure(err)
				m.Notice(m.Text().Lookup(textMoveCancelFailed), []kittui.DialogLine{{Text: why, Style: kittui.StyleWarn}, {Text: next, Style: kittui.StyleHint}})
				return nil
			}
			return tea.Batch(m.learnMove(res), m.followNow(id))
		})
	}
}
