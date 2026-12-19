package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// overviewCardHeight is the height of a card: the title in the top edge, one line of value.
const overviewCardHeight = 3

// ovItem is a selectable place of the drawn overview: its identity, what it opens and its cells in the workspace.
type ovItem struct {
	key   string
	area  kittui.AreaID
	stack stackRef
	rect  kittui.Rect
}

// ovBlock is lines of the overview with the items among them; the rects of the items are relative to the first line.
type ovBlock struct {
	lines []string
	items []ovItem
}

func (b *ovBlock) add(o ovBlock) {
	for _, it := range o.items {
		it.rect.Y += len(b.lines)
		b.items = append(b.items, it)
	}
	b.lines = append(b.lines, o.lines...)
}

// cardGrid is how many cards stand in a row and how many rows they take; the rows are as even as they can be.
func (m *Model) cardGrid(cards []ovCard, width int) (per, rows int) {
	need := 8
	for _, c := range cards {
		// The title sits in the top edge with the mark of the selection before it.
		need = max(need, lipgloss.Width(m.text.Lookup(c.title))+2+4)
	}
	per = max(min(len(cards), (width+1)/(need+1)), 1)
	rows = (len(cards) + per - 1) / per
	return (len(cards) + rows - 1) / rows, rows
}

func (m *Model) cardsHeight(cards []ovCard, width int) int {
	_, rows := m.cardGrid(cards, width)
	return rows * overviewCardHeight
}

// cardsBlock draws the cards of a row side by side, a space between them; the cards of a row share the width.
func (m *Model) cardsBlock(cards []ovCard, width int, sel string) ovBlock {
	per, rows := m.cardGrid(cards, width)
	var b ovBlock
	for r := range rows {
		parts := cards[r*per : min((r+1)*per, len(cards))]
		space := width - (len(parts) - 1)
		var drawn [][]string
		x := 0
		for c, card := range parts {
			w := space / len(parts)
			if c < space%len(parts) {
				w++
			}
			drawn = append(drawn, m.styles.Card(m.text.Lookup(card.title), card.value, "", w, overviewCardHeight, sel == "card:"+card.key))
			b.items = append(b.items, ovItem{key: "card:" + card.key, area: card.area,
				rect: kittui.Rect{X: x, Y: r * overviewCardHeight, Width: w, Height: overviewCardHeight}})
			x += w + 1
		}
		for i := range overviewCardHeight {
			row := make([]string, len(drawn))
			for c := range drawn {
				row[c] = drawn[c][i]
			}
			b.lines = append(b.lines, strings.Join(row, " "))
		}
	}
	return b
}

// lineSection is a title and rows lines below it; empty says so when there are no lines. Without a title the lines
// stand alone.
func (m *Model) lineSection(title, empty kittui.TextID, lines []ovLine, rows, width int, sel string) ovBlock {
	var b ovBlock
	if title != "" {
		b.lines = append(b.lines, "  "+m.styles.Render(kittui.StyleTitle, m.text.Lookup(title)))
	}
	if len(lines) == 0 && empty != "" {
		for _, l := range kittui.Wrap(m.text.Lookup(empty), max(width-2, 1)) {
			b.lines = append(b.lines, "  "+m.styles.Render(kittui.StyleHint, l))
		}
		return b
	}
	lines = lines[:min(len(lines), rows)]
	labelW, midW, wordW := 0, 0, 0
	for _, l := range lines {
		labelW, midW, wordW = max(labelW, lipgloss.Width(l.label)), max(midW, lipgloss.Width(l.mid)), max(wordW, lipgloss.Width(l.word))
	}
	if midW > 0 {
		midW += 2
	}
	labelW = max(min(labelW, width-4-midW-wordW), 4)
	for _, l := range lines {
		b.lines = append(b.lines, m.lineRow(l, sel == l.key, labelW, midW, width))
		b.items = append(b.items, ovItem{key: l.key, area: l.area, stack: l.stack, rect: kittui.Rect{Y: len(b.lines) - 1, Width: width, Height: 1}})
	}
	return b
}

// lineRow is one row: the mark of the selection, the label, the middle column and the word at the end. The
// selected row is marked by "> " as well as by its colour.
func (m *Model) lineRow(l ovLine, selected bool, labelW, midW, width int) string {
	prefix := "  "
	if selected {
		prefix = "> "
	}
	left := prefix + kittui.Pad(kittui.Clip(l.label, labelW), labelW) + "  "
	if midW > 0 {
		left += kittui.Pad(l.mid, midW-2) + "  "
	}
	word := kittui.Clip(l.word, max(width-lipgloss.Width(left), 0))
	if selected {
		return m.styles.Render(kittui.StyleActive, left+word)
	}
	return left + m.styles.Render(l.tone, word)
}
