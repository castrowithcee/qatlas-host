package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

// selectedResource is the row under the cursor of the page.
func (m *Model) selectedResource() (resourcealert.Kind, bool) {
	p := &m.sys.res
	if p.list == nil || p.cur == nil {
		return "", false
	}
	id, ok := p.list.Selected()
	return resourcealert.Kind(id), ok
}

// resourcesView draws the page: before a read what is going on, then what the watch does, the list of its rules and
// below it the marked rule in words.
func (m *Model) resourcesView(width, height int) string {
	p, t := &m.sys.res, m.text
	if p.cur == nil {
		var lines []string
		switch {
		case p.broken != "":
			lines = m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(kittui.TextError, p.broken), width)
		case p.err != nil:
			lines = m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(kittui.TextError, t.Lookup(textResFailed, p.err.Error())), width)
		default:
			lines = []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textResReading), width)}
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	head := append(m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textResIntro), width), "")
	head = head[:min(len(head), max(height-len(resourceRows)-2, 0))]
	var detail []string
	if room := height - len(head) - len(resourceRows) - 2; room >= 3 {
		if k, ok := m.selectedResource(); ok {
			detail = m.framed(m.resourceName(k), "", width, room, func(w int) []string {
				return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(resourceTexts[k]), w)
			})
		}
	}
	view := m.listView(p.list, width, max(height-len(head)-len(detail), 1), len(head))
	return strings.Join(append(append(head, view), detail...), "\n")
}

// resourcesFooter is the key line of the page.
func (m *Model) resourcesFooter(own, common, nav []kittui.Hint) []kittui.Hint {
	p := &m.sys.res
	if p.list == nil {
		return append(own, common...)
	}
	return m.listFooter(p.list, len(resourceRows), textKeyChange, append(own, common...), nav)
}

func (m *Model) resourcesBarActions() []kittui.BarAction {
	if _, ok := m.selectedResource(); ok {
		return []kittui.BarAction{barButton(actEdit, textKeyChange)}
	}
	return nil
}

// resourcesAction is the action of a key on the page; nil for a key that is none there.
func (m *Model) resourcesAction(id kittui.ActionID) func() tea.Cmd {
	if id == actEdit {
		return m.resourcesOpen
	}
	return nil
}
