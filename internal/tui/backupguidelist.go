package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// The overview of the restore: every step with its state and what became of it. The mark stands on the step to go on
// with, so enter goes on.

// guideList is the list of the steps, built again when the language changed; nil where the kit refused it.
func (m *Model) guideList() *kittui.List {
	g := &m.bk.guide
	if g.list != nil && g.lang == m.lang {
		return g.list
	}
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{{Title: textColGdStep}, {Title: textColGdState}, {Title: textColGdNote, Flex: true}},
		Keys: listKeys(), Search: kittui.SearchNone, Empty: textGdReading}, m.keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	g.list, g.lang = l, m.lang
	m.fillGuide()
	return l
}

// fillGuide sets the rows and marks the next step while the overview is shown.
func (m *Model) fillGuide() {
	g := &m.bk.guide
	l := m.guideList()
	if l == nil {
		return
	}
	items := make([]kittui.ListItem, len(g.view.Steps))
	for i, s := range g.view.Steps {
		items[i] = kittui.ListItem{ID: kittui.ItemID(s.ID), Cells: []string{m.guideNumbered(i, s.ID), m.guideStateText(s), kittui.Escape(m.guideNote(s))}}
	}
	if err := l.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	if g.open != "" {
		return
	}
	at := g.view.Next
	for _, s := range g.view.Steps {
		if s.State == guided.Running {
			at = s.ID
		}
	}
	if at != "" {
		l.Select(kittui.ItemID(at))
	}
}

func (m *Model) guideNumbered(i int, id guided.ID) string {
	n := strconv.Itoa(i + 1)
	return strings.Repeat(" ", 2-len(n)) + n + "  " + m.text.Lookup(guideTitle(id))
}

var guideStateTexts = map[guided.State]kittui.TextID{guided.Open: textGdOpen, guided.Running: textGdRunning, guided.Done: textGdDone,
	guided.Skipped: textGdSkipped, guided.Failed: textGdFailed, guided.Waiting: textGdWaiting}

var guideGlyphs = map[guided.State]kittui.Glyph{guided.Running: kittui.GlyphStatus, guided.Done: kittui.GlyphOK, guided.Failed: kittui.GlyphFail,
	guided.Waiting: kittui.GlyphWarning}

// guideStateText is the state of a step as a word, behind its mark.
func (m *Model) guideStateText(s guided.StepView) string {
	mark := " "
	if g, ok := guideGlyphs[s.State]; ok {
		mark = m.styles.Glyph(g)
	}
	word := guideStateTexts[s.State]
	if s.Cause == guided.TakenBack {
		word = textGdBack
	}
	return mark + " " + m.text.Lookup(word)
}

// guideNote is what to know about a step in a few words.
func (m *Model) guideNote(s guided.StepView) string {
	t := m.text
	switch {
	case m.guideOverdue(s):
		return t.Lookup(textGdNoteOverdue)
	case s.State == guided.Waiting:
		return t.Lookup(textGdNoteWaiting, s.RevertAt.In(m.loc).Format("15:04"))
	case s.Cause == guided.TakenBack:
		return t.Lookup(textGdNoteBack)
	case s.Cause == guided.Unfinished:
		return t.Lookup(textSecUnfinished)
	case s.Cause == guided.TargetGone:
		return t.Lookup(textGdNoteTarget)
	case s.Cause != "":
		return t.Lookup(textGdNoteCut)
	case s.Error != "":
		return s.Error
	case s.State != guided.Done:
		return ""
	case s.Counts.Missed > 0:
		return t.Lookup(textGdNoteMissed, s.Counts.Missed)
	case s.Counts.Applied > 0:
		return t.Lookup(textGdNoteApplied, s.Counts.Applied)
	case s.Counts != (guided.Counts{}):
		return t.Lookup(textGdNoteNothing)
	}
	return ""
}

// guideOverview draws the head and the list.
func (m *Model) guideOverview(width, height int) string {
	g, t := &m.bk.guide, m.text
	var head []string
	switch {
	case g.view.Snapshot == "":
		head = m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textGdBegin), width)
	case m.guideComplete():
		head = m.wrapped(detailMargin, kittui.StyleOK, t.Lookup(textGdComplete), width)
	default:
		head = m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textGdFrom, kittui.Escape(g.view.Snapshot), kittui.Escape(g.view.Target)), width)
	}
	head = append(head, "")
	l := m.guideList()
	if l == nil {
		return m.guideLines(head, height)
	}
	l.SetFocused(m.focus() == kittui.ZoneRows)
	head = head[:min(len(head), max(height-minListRows, 0))]
	return strings.Join(append(head, m.listView(l, width, max(height-len(head), 1), len(head))), "\n")
}

// guideComplete says that every step is done or left out.
func (m *Model) guideComplete() bool {
	for _, s := range m.bk.guide.view.Steps {
		if s.State != guided.Done && s.State != guided.Skipped {
			return false
		}
	}
	return true
}

// guideKey moves through the list shown. Esc leads from a step back to the overview.
func (m *Model) guideKey(id kittui.ActionID) (tea.Cmd, bool) {
	g := &m.bk.guide
	l := m.guideShownList()
	if l != nil && id != actEnter {
		if _, handled := l.Act(id); handled {
			return nil, true
		}
	}
	switch {
	case id == actBack && g.open != "" && g.step.snaps != nil:
		g.step = guideStep{}
		m.fillGuideStep()
		return nil, true
	case id == actBack && g.open != "":
		return m.openGuideStep(""), true
	case id == actUp || id == actBack:
		m.setZone(m.above())
		return nil, true
	}
	return m.tabKey(id)
}

// guideShownList is the list on the screen; nil where the page shows none.
func (m *Model) guideShownList() *kittui.List {
	g := &m.bk.guide
	switch {
	case !g.read || g.err != "":
		return nil
	case g.open == "":
		return m.guideList()
	}
	return g.step.list
}

// guideButtons are the actions of the page, the one to go on with first.
func (m *Model) guideButtons() []kittui.Hint {
	g := &m.bk.guide
	if g.reading || g.running != "" {
		return nil
	}
	switch {
	case g.unusable:
		return []kittui.Hint{dangerButton(actRemove, textKeyGdDiscard)}
	case g.err != "" || !g.read:
		return []kittui.Hint{pageButton(actEnter, textKeyGdRead)}
	case g.open != "":
		return m.guideStepButtons()
	}
	out := []kittui.Hint{pageButton(actEnter, textKeyGdOpen)}
	if g.view.Snapshot != "" {
		out = append(out, dangerButton(actRemove, textKeyGdDiscard))
	}
	return out
}

func (m *Model) guideFooter(common []kittui.Hint) []kittui.Hint {
	own := m.guideButtons()
	if m.bk.guide.step.ticks() && m.bk.guide.open != "" {
		own = append(own, m.tickHint())
	}
	return append(own, common...)
}

// guideAction runs a key of the page; handled is false for a key it offers no action for.
func (m *Model) guideAction(id kittui.ActionID) (tea.Cmd, bool) {
	g := &m.bk.guide
	offered := false
	for _, h := range m.guideButtons() {
		offered = offered || h.Action == id
	}
	switch {
	case !offered:
		return nil, id == actEnter
	case id == actRemove:
		m.askGuideDiscard()
		return nil, true
	case g.err != "" || !g.read:
		return m.readGuide(), true
	case g.open != "":
		return m.guideStepAction(id), true
	}
	if chosen, ok := m.guideList().Selected(); ok {
		return m.openGuideStep(guided.ID(chosen)), true
	}
	return nil, true
}

// askGuideDiscard asks to forget the progress. What was restored stays.
func (m *Model) askGuideDiscard() {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleGdDiscard, question: t.Lookup(textAskGdDiscard), consequence: t.Lookup(textWhatGdDiscard), danger: true,
		args: []string{"backup", "restore-host", "discard", "--confirm", "--output", "json"},
		done: func(r sudoRun) tea.Cmd {
			g := &m.bk.guide
			if len(r.out) == 0 {
				g.err = r.problem
				return nil
			}
			*g = guideState{}
			return m.readGuide()
		}})
}
