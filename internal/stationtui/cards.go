package stationtui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// pageCards are the cards of the page shown and their title lines that fold.
type pageCards struct {
	cards tuiparts.Cards
	marks tuiparts.FoldMarks
}

// cardsOver draws the cards at the top of the page and below them the page, which draw makes in the rows left.
func (m *model) cardsOver(list *kittui.List, cards []tuiparts.Card, width, height int, draw func(height int) string) string {
	if len(cards) == 0 {
		return draw(height)
	}
	c := &m.cards
	look := tuiparts.CardLook{Styles: m.styles, Keys: m.pageKeys(), Text: m.text, Width: width, Focused: !m.onSidebar()}
	head := c.cards.Above(look, &c.marks, cards, max(height-tuiparts.MinListRows, 0), 0)
	if list != nil && c.marks.Current(nil) >= 0 {
		list.SetFocused(false)
	}
	m.body = append(m.body, c.marks.Targets()...)
	from := len(m.body)
	view := draw(max(height-len(head), 1))
	for i := from; i < len(m.body); i++ {
		m.body[i].Rect.Y += len(head)
	}
	out := strings.Split(strings.Join(append(head, view), "\n"), "\n")
	return strings.Join(out[:min(len(out), height)], "\n")
}

// cardClick folds the card whose title line was clicked, or takes the way of the key a button stands for.
func (m *model) cardClick(res kittui.MouseResult) (tea.Cmd, bool) {
	if m.cards.marks.Click(res) {
		return nil, true
	}
	if id := m.cards.cards.Click(res); id != "" {
		return m.runHint(id), true
	}
	return nil, false
}

// cardKey is a key while a title line is marked: up and down move between them, enter folds the marked one.
func (m *model) cardKey(msg tea.KeyPressMsg) bool {
	marks := &m.cards.marks
	if m.onSidebar() || marks.Current(nil) < 0 {
		return false
	}
	id, ok := m.pageKeys().Match(msg, kittui.InputNavigation)
	switch {
	case !ok:
		return false
	case id == tuiparts.ActEnter:
		marks.Toggle(nil)
	case id == tuiparts.ActDown:
		if !marks.Move(id, nil) {
			marks.Mark("")
		}
	case id == tuiparts.ActUp:
		if !marks.Move(id, nil) {
			marks.Mark("")
			m.move(kittui.ActionBack)
		}
	default:
		return false
	}
	return true
}

// cardHints are hints with enter as the key that folds, while a card is marked.
func (m *model) cardHints(hints []kittui.Hint) []kittui.Hint {
	if m.onSidebar() || m.cards.marks.Current(nil) < 0 {
		return hints
	}
	out := []kittui.Hint{{Action: tuiparts.ActEnter, Label: kittui.TextSectionsFold, Priority: 1}}
	for _, h := range hints {
		if h.Action != tuiparts.ActEnter {
			out = append(out, h)
		}
	}
	return out
}
