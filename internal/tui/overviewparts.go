package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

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

// cardHeight is the height of the cards of a group: the title in the top edge, the value and, when a card of the group
// has one, a note.
func cardHeight(cards []ovCard) int {
	if slices.ContainsFunc(cards, func(c ovCard) bool { return c.note != "" }) {
		return 4
	}
	return 3
}

// cardGrid is how many cards stand in a row and how many rows they take; the rows are as even as they can be.
func (m *Model) cardGrid(cards []ovCard, width int) (per, rows int) {
	need := 8
	for _, c := range cards {
		// The title sits in the top edge with the mark of the selection before it.
		need = max(need, lipgloss.Width(c.title)+2+4, lipgloss.Width(c.note)+4)
	}
	per = max(min(len(cards), (width+1)/(need+1)), 1)
	rows = (len(cards) + per - 1) / per
	return (len(cards) + rows - 1) / rows, rows
}

func (m *Model) cardsHeight(cards []ovCard, width int) int {
	if len(cards) == 0 {
		return 0
	}
	_, rows := m.cardGrid(cards, width)
	return rows * cardHeight(cards)
}

// card is the Card of the kit with the value in its own tone.
func (m *Model) card(c ovCard, width, height int, selected bool) []string {
	title, inner := c.title, max(width-4, 0)
	if selected {
		title = "> " + title
	}
	centred := func(style kittui.TextStyle, text string) string {
		text = m.styles.Truncate(kittui.Escape(text), inner)
		return strings.Repeat(" ", (inner-lipgloss.Width(text))/2) + m.styles.Render(style, text)
	}
	tone := c.tone
	if tone == kittui.StyleText {
		tone = kittui.StyleActive
	}
	content := []string{centred(tone, c.value)}
	if c.note != "" {
		content = append(content, centred(kittui.StyleHint, c.note))
	}
	pad := make([]string, max((height-2-len(content))/2, 0))
	return m.styles.Panel(title, "", append(pad, content...), width, height, selected)
}

// cardsBlock draws the cards of a row side by side, a space between them; the cards of a row share the width.
func (m *Model) cardsBlock(cards []ovCard, width int, sel string) ovBlock {
	var b ovBlock
	if len(cards) == 0 {
		return b
	}
	per, rows := m.cardGrid(cards, width)
	height := cardHeight(cards)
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
			drawn = append(drawn, m.card(card, w, height, sel == "card:"+card.key))
			b.items = append(b.items, ovItem{key: "card:" + card.key, area: card.area,
				rect: kittui.Rect{X: x, Y: r * height, Width: w, Height: height}})
			x += w + 1
		}
		for i := range height {
			row := make([]string, len(drawn))
			for c := range drawn {
				row[c] = drawn[c][i]
			}
			b.lines = append(b.lines, strings.Join(row, " "))
		}
	}
	return b
}

// labelWidth is the column of the labels that the lines of every section share, so no label of one section moves the
// values of another; a longer label wraps.
func labelWidth(d ovData, width int) int {
	w := 4
	for _, s := range d.sections {
		for _, g := range s.groups {
			for _, l := range g.lines {
				w = max(w, lipgloss.Width(l.label))
			}
		}
	}
	return min(w, max(width/3, 12), 40)
}

// midWidth is the column of the middle part of the lines with its gap, 0 when none has one.
func midWidth(lines []ovLine) int {
	w := 0
	for _, l := range lines {
		w = max(w, lipgloss.Width(l.mid))
	}
	if w > 0 {
		w += 2
	}
	return w
}

// lineSection is a title and lines below it in at most rows lines, each line whole; empty says so when there are no
// lines. Without a title the lines stand alone.
func (m *Model) lineSection(title, empty kittui.TextID, lines []ovLine, rows, width, labelW int, sel string) ovBlock {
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
	midW, head := midWidth(lines), len(b.lines)
	for _, l := range lines {
		drawn := m.lineRows(l, sel == l.key, labelW, midW, width)
		if len(b.lines)-head+len(drawn) > rows {
			break
		}
		b.items = append(b.items, ovItem{key: l.key, area: l.area, stack: l.stack, rect: kittui.Rect{Y: len(b.lines), Width: width, Height: len(drawn)}})
		b.lines = append(b.lines, drawn...)
	}
	return b
}

// lineRows is one line: the mark of the selection, the label, the middle column and the word at the end, on more
// than one line when the label or the word is too long. The selected line is marked by "> " as well as by its colour.
func (m *Model) lineRows(l ovLine, selected bool, labelW, midW, width int) []string {
	label := kittui.Wrap(l.label, labelW)
	word := kittui.Wrap(l.word, max(width-2-labelW-2-midW, 1))
	out := make([]string, max(len(label), len(word)))
	for i := range out {
		prefix, mid, name, text := "  ", "", "", ""
		if i == 0 {
			mid = l.mid
			if selected {
				prefix = "> "
			}
		}
		if i < len(label) {
			name = label[i]
		}
		if i < len(word) {
			text = word[i]
		}
		left := prefix + kittui.Pad(name, labelW) + "  "
		if midW > 0 {
			left += kittui.Pad(mid, midW-2) + "  "
		}
		text = kittui.Clip(text, max(width-lipgloss.Width(left), 0))
		if selected {
			out[i] = m.styles.Render(kittui.StyleActive, left+text)
		} else {
			out[i] = left + m.styles.Render(l.tone, text)
		}
	}
	return out
}
