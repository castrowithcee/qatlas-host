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

// overviewLayout stacks the sections in the order of the screen. A small terminal gives them up from the last of
// this order: the runs, then the services, then the cards. The load and the hints stay longest: the load gives up
// lines only to leave the hints a title and one line.
func (m *Model) overviewLayout(d ovData, width, height int, sel string) ovBlock {
	usage := m.usageSection(width)
	usageRows := min(len(usage), max(height-2, 1))
	room := height - usageRows
	revFull, hintFull, runFull := 1+len(m.revertExplain(width))+len(d.reverts), 1+max(len(d.hints), 1), 1+max(len(d.runs), 1)
	if len(d.reverts) == 0 {
		revFull = 0
	}
	cardH, svcH := m.cardsHeight(d.cards, width), 1+len(d.services)
	// The sections in the order they are kept, with the least and the most lines each takes. A change that waits for
	// a confirmation comes first with all its lines: it has a deadline.
	sizes := [5][2]int{{min(revFull, room), revFull}, {2, hintFull}, {cardH, cardH}, {svcH, svcH}, {2, runFull}}
	if !m.deployShown() {
		// The runs are about stacks, and so is what needs attention, except a restart of the host.
		sizes[4] = [2]int{}
		if len(d.hints) == 0 {
			sizes[1] = [2]int{}
		}
	}
	var got [5]int
	for i, s := range sizes {
		if room < s[0] {
			break
		}
		got[i], room = s[0], room-s[0]
	}
	for i, s := range sizes {
		if got[i] > 0 {
			n := min(room, s[1]-got[i])
			got[i], room = got[i]+n, room-n
		}
	}
	var out ovBlock
	out.add(ovBlock{lines: usage[:usageRows]})
	if got[0] > 0 {
		out.add(m.revertBlock(d.reverts, got[0], width, sel))
	}
	if got[2] > 0 {
		out.add(m.cardsBlock(d.cards, width, sel))
	}
	if got[3] > 0 {
		out.add(m.lineSection(textOvTitleServices, "", d.services, got[3]-1, width, sel))
	}
	if got[1] > 0 {
		out.add(m.lineSection(textOvTitleAttention, textOvNoAttention, d.hints, got[1]-1, width, sel))
	}
	if got[4] > 0 {
		out.add(m.lineSection(textOvTitleRuns, textOvNoRuns, d.runs, got[4]-1, width, sel))
	}
	return out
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

// lineSection is a title and rows lines below it; empty says so when there are no lines.
func (m *Model) lineSection(title, empty kittui.TextID, lines []ovLine, rows, width int, sel string) ovBlock {
	b := ovBlock{lines: []string{"  " + m.styles.Render(kittui.StyleTitle, m.text.Lookup(title))}}
	if len(lines) == 0 && empty != "" {
		b.lines = append(b.lines, "  "+m.styles.Render(kittui.StyleHint, kittui.Clip(m.text.Lookup(empty), max(width-2, 1))))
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
	for i, l := range lines {
		b.lines = append(b.lines, m.lineRow(l, sel == l.key, labelW, midW, width))
		b.items = append(b.items, ovItem{key: l.key, area: l.area, stack: l.stack, rect: kittui.Rect{Y: i + 1, Width: width, Height: 1}})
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
