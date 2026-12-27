package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// What asks the person to act, or makes a page incomplete, stands at the top of the page as a card, never as a coloured
// line. States in rows and fields keep their colour, and everything else on a page stays calm.

// pageCards are the cards of the page shown: the title lines that fold, and the text or the list they belong to.
type pageCards struct {
	cards tuiparts.Cards
	marks tuiparts.FoldMarks
	// scroll is the position of a page that is a text; nil where the cards stand above a list.
	scroll **kittui.ScrollArea
	// dimmed is the list whose cursor gives way to the marked title line.
	dimmed *kittui.List
}

// newCardDrawing forgets the cards of the last drawing.
func (m *Model) newCardDrawing() {
	m.cards.marks.Reset(0)
	m.cards.scroll = nil
}

func (m *Model) cardLook(width int) tuiparts.CardLook {
	return tuiparts.CardLook{Styles: m.styles, Keys: m.pageKeys(), Text: m.text, Width: width, Focused: m.focus() == kittui.ZoneRows}
}

// cardsAbove are the lines above list: the cards at the top of the page, then the calm lines. The list keeps its
// least height; nil is a page that shows no list, whose cards have all the room.
func (m *Model) cardsAbove(list *kittui.List, cards []tuiparts.Card, calm []string, width, height int) []string {
	c, room := &m.cards, height
	if list != nil {
		room = max(height-minListRows, 0)
	}
	head := c.cards.Above(m.cardLook(width), &c.marks, cards, room, len(calm))
	if len(head) > 0 {
		m.parts = append(m.parts, mousePart{rect: kittui.Rect{Width: width, Height: len(head)}, targets: c.marks.Targets(), click: m.cardClick})
	}
	m.dimList(list)
	head = append(head, calm...)
	return head[:min(len(head), room)]
}

// dimList hides the cursor of list while a title line is marked, so the page never shows two.
func (m *Model) dimList(list *kittui.List) {
	c := &m.cards
	marked := list != nil && c.marks.Current(nil) >= 0
	// Not every list gets its cursor back with the focus, so the one hidden here waits for it.
	if c.dimmed != nil && (c.dimmed != list || !marked && m.focus() == kittui.ZoneRows) {
		c.dimmed.SetFocused(true)
		c.dimmed = nil
	}
	if marked {
		list.SetFocused(false)
		c.dimmed = list
	}
}

// cardsText draws a page that is a text with its cards at the top, both scrolled together by the position in at.
// build draws the text in the width it is given.
func (m *Model) cardsText(at **kittui.ScrollArea, cards []tuiparts.Card, width, height int, build func(width int) []string) string {
	c, area := &m.cards, m.scrollArea(at)
	inner := area.ContentWidth(width)
	c.scroll = at
	c.marks.Reset(height)
	lines := append(c.cards.Rows(m.cardLook(inner), &c.marks, cards), build(inner)...)
	c.marks.Scroll(area)
	view := m.scrollPart(area, lines, c.marks.Targets(), width, height, 0)
	m.parts[len(m.parts)-1].click = m.cardClick
	return view
}

// cardClick folds the card whose title line was clicked, or takes the way of the key a button stands for.
func (m *Model) cardClick(res kittui.MouseResult) tea.Cmd {
	m.setZone(kittui.ZoneRows)
	if m.cards.marks.Click(res) {
		return nil
	}
	if id := m.cards.cards.Click(res); id != "" {
		return m.actionClick(id)
	}
	return nil
}

// markedCard says whether the keys act on the title line of a card.
func (m *Model) markedCard() bool {
	c := &m.cards
	return m.focus() == kittui.ZoneRows && !m.formShown() && c.marks.Current(c.area()) >= 0
}

func (c *pageCards) area() *kittui.ScrollArea {
	if c.scroll == nil {
		return nil
	}
	return *c.scroll
}

// cardKey is a key on a page with cards: up and down move between their title lines, enter folds the marked one, and
// a page that is a text scrolls. handled is false for every other key.
func (m *Model) cardKey(id kittui.ActionID) (handled bool) {
	c := &m.cards
	if m.focus() != kittui.ZoneRows || m.formShown() {
		return false
	}
	marked := m.markedCard()
	switch {
	case marked && id == actEnter:
		c.marks.Toggle(c.area())
		return true
	case c.scroll != nil:
		if scrollKey(id) {
			m.scrollMarks(c.scroll, &c.marks, id)
			return true
		}
	case marked && id == actDown:
		if !c.marks.Move(id, nil) {
			c.marks.Mark("")
		}
		return true
	case marked && id == actUp:
		if !c.marks.Move(id, nil) {
			m.setZone(m.above())
		}
		return true
	case scrollKey(id) || id == actSearch:
		c.marks.Mark("") // the key goes to the list
	}
	return false
}

// leaveTop is up at the first row of a list: to the last card that folds above it, else to the line above.
func (m *Model) leaveTop() {
	if m.focus() == kittui.ZoneRows && m.cards.scroll == nil && m.cards.marks.Last() {
		return
	}
	m.setZone(m.above())
}

// cardHints are hints with enter as the key that folds, while a card is marked.
func (m *Model) cardHints(hints []kittui.Hint) []kittui.Hint {
	if m.modal != nil || !m.markedCard() {
		return hints
	}
	out := []kittui.Hint{{Action: actEnter, Label: kittui.TextSectionsFold, Priority: 1}}
	for _, h := range hints {
		if h.Action != actEnter {
			out = append(out, h)
		}
	}
	return out
}

// reloadButton is the button of a card that reading the page again solves.
func reloadButton() kittui.Hint { return pageButton(actReload, kittui.TextKeyReload) }

// failedCard says that a read failed and why; older says that the page still shows what was read before.
func (m *Model) failedCard(id, title, cause string, older bool) tuiparts.Card {
	if older {
		cause += "\n" + m.text.Lookup(textCardOlder)
	}
	return tuiparts.Card{ID: id, Kind: kittui.NoticeError, Title: title, Text: cause, Button: reloadButton()}
}

// staleCard says that the host was changed since the page was read.
func (m *Model) staleCard(id string) tuiparts.Card {
	return tuiparts.Card{ID: id, Kind: kittui.NoticeWarning, Title: m.text.Lookup(textCardStale), Text: m.text.Lookup(textCardStaleDo), Button: reloadButton()}
}

// missingCard says what a page lacks, a line for each cause; false without one.
func (m *Model) missingCard(id string, title kittui.TextID, causes []string) (tuiparts.Card, bool) {
	return tuiparts.Card{ID: id, Kind: kittui.NoticeWarning, Title: m.text.Lookup(title), Text: strings.Join(causes, "\n"), Button: reloadButton()}, len(causes) > 0
}

// hostCause is why the host service gave no answer, in words a person without admin training understands.
func (m *Model) hostCause(err error) string {
	var remote *control.Error
	switch {
	case errors.Is(err, errNoHostLog), errors.Is(err, errNoHostProposals), errors.Is(err, errNoHostStations):
		return m.text.Lookup(textAnoNoChannel)
	case errors.Is(err, client.ErrNotRunning):
		return m.text.Lookup(textCardServiceDown)
	case errors.Is(err, client.ErrNoAccess),
		errors.As(err, &remote) && (remote.Code == control.CodeNotAdmin || remote.Code == control.CodeNoAccess):
		return m.text.Lookup(textLogNoAccess)
	case errors.As(err, &remote):
		return remote.Message
	}
	return err.Error()
}
