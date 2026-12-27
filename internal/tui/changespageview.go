package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// minChangeRows is what the list of the page keeps of the workspace below long notes and above a long panel.
const minChangeRows = 6

// changesPageInput is the input focus of the page: a search in the list or in the diff takes text.
func (m *Model) changesPageInput() kittui.InputFocus {
	c := &m.chg
	switch {
	case m.setupShown() || c.list == nil:
		return kittui.InputNavigation
	case m.shownRollout() != nil:
		return c.ro.view.Input()
	case c.diff != nil:
		return c.input()
	}
	return c.list.Input()
}

// changesPageTyped gives a key to the diff or to the list; enter opens the marked row.
func (m *Model) changesPageTyped(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	c := &m.chg
	switch {
	case m.shownRollout() != nil:
		return m.rolloutTyped(msg)
	case c.diff != nil:
		return nil, c.diff.text != nil && c.diff.text.Update(msg)
	case c.list == nil:
		return nil, false
	}
	open, handled := c.list.Update(msg)
	m.takeChangeTicks()
	if open != "" {
		return m.openChangeRow(open), true
	}
	return nil, handled
}

// openChangeRow folds the files of a group out or in, and opens the diff of a file.
func (m *Model) openChangeRow(id kittui.ItemID) tea.Cmd {
	c := &m.chg
	row, ok := c.rows[id]
	if !ok {
		return nil
	}
	g := c.groups[row.group]
	if row.file != "" {
		return m.askDiffOf(&c.diffPane, g.engine, g.folder, row.file)
	}
	c.opened[g.key()] = !c.opened[g.key()]
	m.fillChangesPage()
	return nil
}

// changesPageKey is a key of the content of the page; handled is false for every key that takes the way of the screen.
func (m *Model) changesPageKey(id kittui.ActionID, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.area != areaChanges || m.focus() != kittui.ZoneRows || m.setupShown() || m.clogShown() || m.doctorShown() {
		return nil, false
	}
	if id == actBack && m.closeOverChanges(msg) {
		return nil, true
	}
	cmd, handled := m.changesPageTyped(msg)
	if !handled && (id == actBack || id == actUp && m.chg.diff == nil) {
		m.setZone(m.above())
		return nil, true
	}
	return cmd, handled
}

// closeOverChanges is esc in what covers the list: it clears a search, else it closes the progress, which runs on, or
// the diff. It is false where the list itself shows.
func (m *Model) closeOverChanges(msg tea.KeyPressMsg) bool {
	c := &m.chg
	switch {
	case m.shownRollout() != nil:
		if !c.ro.view.Update(msg) {
			c.ro.open = false
		}
	case c.diff != nil:
		c.back(msg)
	default:
		return false
	}
	return true
}

// changesPageAction acts on a letter of the page.
func (m *Model) changesPageAction(id kittui.ActionID) (tea.Cmd, bool) {
	c := &m.chg
	if m.shownRollout() != nil || c.diff != nil || c.list == nil {
		return nil, false
	}
	switch id {
	case actTickReady:
		m.tickReadyChanges()
		return nil, true
	case actCommit:
		return m.commitChosen(), true
	case actChanges:
		return m.openFolderOfChange()
	}
	return nil, false
}

// commitChosen asks to commit the chosen groups; while a commit runs the key shows its progress instead.
func (m *Model) commitChosen() tea.Cmd {
	if m.chg.ro.running {
		m.chg.ro.open = true
		return nil
	}
	groups := m.chosenChanges()
	if len(groups) == 0 {
		m.info(m.text.Lookup(textChgNoneTicked))
		return nil
	}
	m.askRollout(groups)
	return nil
}

// openFolderOfChange opens the view of the folder of the marked group, where a change is discarded, a merge settled and
// a refusal overridden; esc leads back to the page.
func (m *Model) openFolderOfChange() (tea.Cmd, bool) {
	g, _, ok := m.selectedChangeRow()
	if !ok {
		return nil, false
	}
	f := control.SourceStatus{Path: g.folder, Engine: g.engine}
	for _, s := range m.snap.status.Engine.Sources {
		if s.Path == g.folder && inEngine(s.Engine, g.engine) {
			f = s
		}
	}
	stack := ""
	if len(g.Stacks) > 0 {
		stack = g.Stacks[0]
	}
	cmd := m.enter(areaStacks)
	m.sf.progress.open, m.sf.history.open = false, false
	m.closeStackFiles()
	cmd = tea.Batch(cmd, m.openChangesOf(f, stack))
	m.sf.changes.fromPage = true
	return cmd, true
}

// changesPageHints are the main actions of the page, which stand first in the action bar.
func (m *Model) changesPageHints() []kittui.Hint {
	c := &m.chg
	if c.diff != nil || m.shownRollout() != nil || c.list == nil || len(c.groups) == 0 {
		return nil
	}
	return []kittui.Hint{pageButton(actCommit, textKeyCommit), pageButton(actTickReady, textKeyTickReady), pageButton(actChanges, textKeyChgFolder)}
}

// changesPageFooter is the key line of the page.
func (m *Model) changesPageFooter(common []kittui.Hint) []kittui.Hint {
	c := &m.chg
	switch {
	case m.shownRollout() != nil:
		return append(m.rolloutHints(), common...)
	case c.diff != nil:
		return append(c.hints(), common...)
	case c.list == nil || len(c.groups) == 0:
		return common
	}
	enter := textKeyChgFiles
	if _, row, ok := m.selectedChangeRow(); ok && row.file != "" {
		enter = textKeyDiff
	}
	return m.listFooter(c.list, len(c.groups), enter, append([]kittui.Hint{{Action: actToggle, Label: textKeyTick, Priority: 1}}, common...))
}

// changesPageView draws the progress of a commit, a diff, or the list with what could not be read above it and the
// marked group below it.
func (m *Model) changesPageView(width, height int) string {
	c, t := &m.chg, m.text
	if m.setupShown() {
		return m.setupView(width, height)
	}
	if r := m.shownRollout(); r != nil {
		return m.rolloutView(r, width, height)
	}
	if c.diff != nil {
		return m.diffView(c.diff, width, height)
	}
	if c.read.loaded && c.lang != m.lang {
		m.fillChangesPage()
	}
	return m.cardsOver(c.list, m.changesPageCards(c), width, height, func(height int) string {
		var head []string
		if c.ro.running {
			head = append(head, m.wrapped(detailMargin, kittui.StyleActive, t.Lookup(textChgUnderWay, m.rolloutLabel()), width)...)
		}
		if !c.read.loaded {
			head = append(head, m.partLines(c.read, width)...)
		}
		head = head[:min(len(head), max(height-minChangeRows, 0))]
		if c.list == nil || !c.read.loaded {
			return strings.Join(head, "\n")
		}
		var foot []string
		if room := height - len(head) - minChangeRows; room >= 3 {
			foot = m.changePanel(width, room)
		}
		c.list.SetFocused(m.focus() == kittui.ZoneRows)
		y, rows := len(head), max(height-len(head)-len(foot), 1)
		view, targets := c.list.View(m.styles, width, rows)
		m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: y, Width: width, Height: rows}, list: c.list, targets: targets,
			click: func(res kittui.MouseResult) tea.Cmd {
				cmd := m.rowClick(c.list, res)
				m.takeChangeTicks()
				return cmd
			}})
		return strings.Join(append(append(head, view), foot...), "\n")
	})
}

// changePanel says what a commit of the marked group does, or why it is not ready and where that is settled.
func (m *Model) changePanel(width, rows int) []string {
	g, _, ok := m.selectedChangeRow()
	if !ok {
		return nil
	}
	t := m.text
	return m.framed(m.groupName(g), m.changeState(g), width, rows, func(width int) []string {
		lines := []string{m.line(detailIndent, kittui.StyleHint, g.folder, width)}
		if !g.Ready {
			lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, g.Detail, width)...)
			return append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textChgHeldHint), width)...)
		}
		id := textChgReadyHint
		switch {
		case len(g.Stacks) == 0:
			id = textChgOtherHint
		case len(g.Stacks) > 1:
			id = textChgSharedHint
		}
		return append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(id), width)...)
	})
}

// changesPageCards say what the page of the changes could not read or cuts.
func (m *Model) changesPageCards(c *changesPage) []tuiparts.Card {
	cards := m.readCards("changespage.read", c.read, textCardChanges)
	if len(c.problems) > 0 {
		cards = append(cards, reloadable(m.pageCard("changespage.problems", kittui.NoticeError, textCardChangesPart, strings.Join(c.problems, "\n"))))
	}
	if c.truncated {
		cards = append(cards, offer(m.pageCard("changespage.cut", kittui.NoticeWarning, textCardListCut, m.text.Lookup(textChgCut)), m.changesPageHints(), actCommit))
	}
	return cards
}
