package tui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// minProgressLog is what the log keeps of the workspace below a long list of stacks and steps.
const minProgressLog = 6

// shownProgress is the progress view while the Stacks area shows it, nil otherwise.
func (m *Model) shownProgress() *updateProgress {
	p := &m.sf.progress
	if m.area != areaStacks || !p.open || p.view == nil || m.set.keyOpen {
		return nil
	}
	return p
}

// openStack is enter on a row of the Stacks list: the progress view for a stack of the update under way, the detail
// for every other stack.
func (m *Model) openStack(id kittui.ItemID) tea.Cmd {
	if r, ok := m.rows[id]; ok && m.progressRunning() != nil {
		p := &m.sf.progress
		for i, name := range p.plan.stacks {
			if name == r.name && inEngine(r.engine, p.plan.engineAt(i)) && i >= len(m.progressOutcomes()) {
				p.open = true
				return nil
			}
		}
	}
	return m.open(id)
}

// progressView draws the view: the title, the stack the update works on with its runs and their steps, the other
// stacks with their state, and the log of the latest run below.
func (m *Model) progressView(p *updateProgress, width, height int) string {
	lines := m.progressLines(p, width)
	if top := max(height-minProgressLog, 1); len(lines) > top {
		lines = lines[:top]
	}
	room := max(height-len(lines), 1)
	view, targets := p.view.View(m.styles, width, room)
	m.logPart(p.view, targets, width, room, len(lines))
	return strings.Join(lines, "\n") + "\n" + view
}

func (m *Model) progressLines(p *updateProgress, width int) []string {
	t := m.text
	outcomes := m.progressOutcomes()
	state := t.Lookup(textProgressRunning, len(outcomes)+1, len(p.plan.stacks))
	if m.progressRunning() == nil {
		ok, failed := countOutcomes(outcomes)
		state = t.Lookup(textProgressDone, ok, failed)
	}
	lines := []string{"  " + m.styles.TitleLine(t.Lookup(textProgressTitle, m.subject(p.plan)), state, max(width-2, 1)), ""}
	focus := m.progressFocus()
	if focus >= 0 {
		lines = append(lines, m.progressStackLines(p, focus, outcomes, width)...)
	}
	for i := range p.plan.stacks {
		if i != focus {
			lines = append(lines, m.progressStackLines(p, i, outcomes, width)...)
		}
	}
	if p.err != nil {
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleFail, m.errorText(p.err), width)...)
	}
	lines = append(lines, "")
	if p.shown.id != "" {
		lines = append(lines, m.line(detailMargin, kittui.StyleActive, t.Lookup(textProgressLog, p.shown.id), width))
	}
	return lines
}

// progressStackLines are the state of one stack, its runs with their steps while it runs or once it ran, and what
// its answer said.
func (m *Model) progressStackLines(p *updateProgress, i int, outcomes []outcome, width int) []string {
	t := m.text
	word, tone := t.Lookup(textProgressWaiting), kittui.StyleHint
	switch {
	case i < len(outcomes) && outcomes[i].failed:
		word, tone = t.Lookup(textOutcomeFailed), kittui.StyleFail
	case i < len(outcomes) && outcomes[i].notRun:
		word, tone = t.Lookup(textOutcomeNotRun), kittui.StyleHint
	case i < len(outcomes):
		word, tone = t.Lookup(textOutcomeOK), kittui.StyleOK
	case i == m.progressAt():
		word, tone = t.Lookup(textStateRunning), kittui.StyleActive
	}
	lines := []string{m.pair(detailMargin, p.plan.stacks[i], word, tone, width)}
	if i == m.progressFocus() {
		if len(p.runs[i]) == 0 && i == m.progressAt() {
			lines = append(lines, m.line(detailIndent, kittui.StyleHint, t.Lookup(textProgressStarting), width))
		}
		for _, r := range p.runs[i] {
			lines = append(lines, m.progressRunLines(r, width)...)
		}
	}
	if i < len(outcomes) {
		for _, l := range outcomes[i].lines {
			lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, l, width)...)
		}
	}
	return lines
}

// progressRunLines are a run with its result and its steps, each with how long it took; the step under way says so.
func (m *Model) progressRunLines(r progressRun, width int) []string {
	t := m.text
	word, tone := t.Lookup(textNoValue), kittui.StyleHint
	switch {
	case r.result != "":
		word, tone = r.result, kittui.StyleText
		if id, ok := resultTexts[r.result]; ok {
			word = t.Lookup(id)
		}
		if s, ok := resultTones[r.result]; ok {
			tone = s
		}
	case r.live():
		word, tone = t.Lookup(textStateRunning), kittui.StyleActive
	}
	// The version change tells the runs of the major steps apart; the log below names the run it shows.
	label := cmp.Or(r.change, r.id)
	lines := []string{m.pair(detailIndent, label, word, tone, width)}
	now := m.now().In(m.loc)
	for i, s := range r.steps {
		took := formatDuration(r.stepEnd(i, now).Sub(s.start))
		if i == len(r.steps)-1 && r.live() && r.result == "" {
			lines = append(lines, m.pair(detailIndent+2, s.name, t.Lookup(textProgressStepNow, took), kittui.StyleActive, width))
			continue
		}
		lines = append(lines, m.pair(detailIndent+2, s.name, took, kittui.StyleHint, width))
	}
	return lines
}

// progressFooter is the key line of the view: the keys of the log, enter for the log in Runs and back to close.
func (m *Model) progressFooter(p *updateProgress, common []kittui.Hint) []kittui.Hint {
	hints := p.view.Hints()
	if p.view.Searching() {
		return hints
	}
	if p.shown.id != "" {
		hints = append([]kittui.Hint{{Action: actEnter, Label: textKeyLog, Priority: 1}}, hints...)
	}
	if _, _, ok := m.refusedFolder(p.outcomes); ok {
		hints = append(hints, kittui.Hint{Action: actChanges, Label: textKeyChanges, Priority: 1})
	}
	if !slices.ContainsFunc(hints, func(h kittui.Hint) bool { return h.Action == actBack }) {
		hints = append(hints, kittui.Hint{Action: actBack, Label: textAnswerClose, Priority: 1})
	}
	return append(hints, common...)
}

// progressAction is a letter or enter in the view: enter opens the log of the run shown in Runs; the keys of the
// list behind it do nothing.
func (m *Model) progressAction(p *updateProgress, id kittui.ActionID) (tea.Cmd, bool) {
	if id == actEnter && p.shown.id != "" {
		return m.showRuns([]runRef{p.shown}), true
	}
	if f, stack, ok := m.refusedFolder(p.outcomes); ok && id == actChanges {
		return m.showChangesOf(f, stack), true
	}
	return nil, true
}

// progressBack is esc in the view: it clears a search of the log, else it closes the view. The update runs on.
func (m *Model) progressBack(p *updateProgress, msg tea.KeyPressMsg) {
	if !p.view.Update(msg) {
		p.open = false
	}
}
