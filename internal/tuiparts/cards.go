package tuiparts

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Card is a note of a page that asks the person to act or says that the page is incomplete. It shows as a Notice of
// the kit and is gone once the page no longer names it. Title and Text are plain text, whole sentences: what is, and
// what to do about it.
type Card struct {
	// ID is stable for the cause and holds no control character: what the person folded stays with it.
	ID          string
	Kind        kittui.NoticeKind
	Title, Text string
	// Button is the action of the page that solves it; the zero value is none. A click takes the way of its key.
	Button kittui.Hint
}

// Cards are the cards of the pages of an interface: the most severe stands first and open, the others show their
// title until the person opens them. The zero value is ready for use.
type Cards struct {
	notices map[string]*kittui.Notice
	// folds is what the person folded, true for open, and last the card folded last.
	folds map[string]bool
	last  string
	// buttons are the actions of the cards drawn last, by card.
	buttons map[string]kittui.ActionID
}

// CardLook is how the cards of a page are drawn.
type CardLook struct {
	Styles kittui.Styles
	Keys   *kittui.Keymap
	Text   kittui.Translator
	Width  int
	// Focused says that the keys act on the content of the page.
	Focused bool
}

// cardRank is the rank of a kind, the most severe first.
func cardRank(k kittui.NoticeKind) int {
	switch k {
	case kittui.NoticeError:
		return 0
	case kittui.NoticeWarning:
		return 1
	}
	return 2
}

// drawnCard is a card and how it stands in a drawing. A card whose text takes one line cannot fold; where the room
// is short it shows its title alone.
type drawnCard struct {
	Card
	open       bool
	full, slim int // its rows open and closed
}

func (d drawnCard) rows() int {
	if d.open {
		return d.full
	}
	return d.slim
}

// Rows draws the cards for a text that scrolls, where all of them have room. marks takes their title lines, with
// their lines counted from the first card.
func (c *Cards) Rows(l CardLook, marks *FoldMarks, cards []Card) []string {
	return c.draw(l, marks, c.sorted(l, cards))
}

// Above draws the cards in at most room rows above a list or a table, with calm rows of other text below them. Where
// the room is short the cards close first, the least severe first and one the person opened after the others. What
// has no room even so gives way to one line that counts it.
func (c *Cards) Above(l CardLook, marks *FoldMarks, cards []Card, room, calm int) []string {
	all := c.sorted(l, cards)
	shown := c.fit(all, room, calm)
	lines := c.draw(l, marks, shown)
	if hidden := len(all) - len(shown); hidden > 0 && len(lines) < room {
		lines = append(lines, Line(l.Styles, Margin, kittui.StyleHint, l.Text.Lookup(TextCardsHidden, hidden), l.Width))
	}
	return lines
}

// sorted are the cards by severity with their heights, and open or closed as the person left them.
func (c *Cards) sorted(l CardLook, cards []Card) []drawnCard {
	c.buttons = map[string]kittui.ActionID{}
	out := make([]drawnCard, len(cards))
	for i, card := range cards {
		out[i].Card = card
	}
	slices.SortStableFunc(out, func(a, b drawnCard) int { return cardRank(a.Kind) - cardRank(b.Kind) })
	for i := range out {
		d := &out[i]
		lines, _, _ := c.card(l, *d, false)
		d.slim = len(lines)
		d.open = true
		lines, _, foldable := c.card(l, *d, false)
		d.full = len(lines)
		if foldable {
			open, folded := c.folds[d.ID]
			d.open = open || !folded && i == 0
		}
	}
	return out
}

// fit closes and drops cards until those left have room, the least severe first. The one the person folded last
// closes only where it has no room at all, else the key would seem to do nothing.
func (c *Cards) fit(cards []drawnCard, room, calm int) []drawnCard {
	cards = slices.Clone(cards)
	over := func(room int) bool {
		sum := 0
		for _, d := range cards {
			sum += d.rows()
		}
		return sum > room
	}
	closeWhile := func(room int, may func(drawnCard) bool) {
		for i := len(cards) - 1; i >= 0 && over(room); i-- {
			if may(cards[i]) {
				cards[i].open = false
			}
		}
	}
	closeWhile(room-calm, func(d drawnCard) bool { _, folded := c.folds[d.ID]; return !folded })
	closeWhile(room, func(d drawnCard) bool { return d.ID != c.last })
	alone := room
	if len(cards) > 1 {
		alone-- // the line that counts the others
	}
	closeWhile(room, func(d drawnCard) bool { return d.full > alone })
	for all := len(cards); len(cards) > 0; {
		left := room
		if len(cards) < all {
			left--
		}
		if !over(left) {
			break
		}
		i := len(cards) - 1
		if i > 0 && cards[i].ID == c.last && cards[i].open {
			i--
		}
		cards = slices.Delete(cards, i, i+1)
	}
	return cards
}

// draw draws the cards one below the other and registers them in marks.
func (c *Cards) draw(l CardLook, marks *FoldMarks, cards []drawnCard) (lines []string) {
	for _, d := range cards {
		rows, targets, foldable := c.card(l, d, l.Focused && marks.Marked(d.ID))
		mark := FoldMark{ID: d.ID, Line: len(lines), Targets: targets}
		if foldable {
			mark.Fold = cardFold{c, d.ID}
		}
		if d.Button.Action != "" {
			c.buttons[d.ID] = d.Button.Action
		}
		marks.Add(mark)
		lines = append(lines, rows...)
	}
	return lines
}

// cardFold folds a card by a key or a click, which it keeps for the next drawings.
type cardFold struct {
	c  *Cards
	id string
}

func (f cardFold) Open() bool { return f.c.notices[f.id].Open() }

func (f cardFold) Toggle() {
	f.c.notices[f.id].Toggle()
	f.keep()
}

func (f cardFold) Click(res kittui.MouseResult) bool {
	if button, handled := f.c.notices[f.id].Click(res); button || !handled {
		return false
	}
	f.keep()
	return true
}

func (f cardFold) keep() {
	if f.c.folds == nil {
		f.c.folds = map[string]bool{}
	}
	f.c.folds[f.id], f.c.last = f.Open(), f.id
}

// card draws one card open or closed.
func (c *Cards) card(l CardLook, d drawnCard, focused bool) (lines []string, targets []kittui.Target, foldable bool) {
	spec := kittui.NoticeSpec{ID: d.ID, Kind: d.Kind, Title: d.Title, Text: d.Text}
	if d.Button.Action != "" {
		spec.Button = l.Text.Lookup(d.Button.Label) + " (" + l.Keys.Label(d.Button.Action) + ")"
	}
	n := c.notices[d.ID]
	var err error
	if n == nil {
		n, err = kittui.NewNotice(spec)
	} else {
		err = n.Set(spec)
	}
	if err != nil {
		panic(err) // the ID, kind and title of every card are set by the page
	}
	if c.notices == nil {
		c.notices = map[string]*kittui.Notice{}
	}
	c.notices[d.ID] = n
	if n.Open() != d.open {
		n.Toggle()
	}
	lines, targets = n.Rows(l.Styles, l.Width, focused)
	if n.Foldable() || d.open {
		return lines, targets, n.Foldable()
	}
	spec.Text, spec.Button = "", ""
	_ = n.Set(spec) // the same ID, kind and title as above
	lines, targets = n.Rows(l.Styles, l.Width, false)
	return lines, targets, false
}

// Click is the action of the button that was clicked; empty for every other click.
func (c *Cards) Click(res kittui.MouseResult) kittui.ActionID {
	for id, action := range c.buttons {
		if button, _ := c.notices[id].Click(res); button {
			return action
		}
	}
	return ""
}
