package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// How long a group of a section stays when a small terminal gives them up: the lower the rank, the longer. The load
// and what needs attention stay longest; a change that waits for a confirmation has a deadline, so it comes first.
const (
	rankUsage = iota
	rankRevert
	rankAttention
	rankCards
	rankServices
	rankRuns
)

// ovKind is how a group of a section is drawn.
type ovKind int

const (
	ovLines  ovKind = iota // a title and lines, or lines alone
	ovCards                // cards side by side
	ovRevert               // the changes with a deadline, with what happens to them
	ovUsage                // the load of the host
)

// ovGroup is a part of a section that a small terminal keeps or gives up as a whole.
type ovGroup struct {
	rank  int
	kind  ovKind
	title kittui.TextID
	empty kittui.TextID // says so when a titled group has no lines
	cards []ovCard
	lines []ovLine
}

// ovSection is what the overview shows of one area under its title. area is where the lines lead, empty for an area
// without a page.
type ovSection struct {
	area   kittui.AreaID
	title  kittui.TextID
	groups []ovGroup
}

// ovData is what the overview shows of the data the other areas read: a section per area with content, in the
// order of the areas.
type ovData struct {
	sections []ovSection
}

// ovPart is a group placed in the layout: its lines at the least and at the most, and the lines it got. The load
// keeps its cards and the notes below them.
type ovPart struct {
	sec, grp int
	lo, hi   int
	got      int
	cards    []ovCard
	notes    []string
}

// overviewLayout stacks the sections in the order of the areas, each under its title. A small terminal gives up
// groups from the highest rank down, whatever the section: the runs, the services, the cards, then what needs
// attention. The load stays longest and gives up lines only to leave the title of its section and one line.
func (m *Model) overviewLayout(d ovData, width, height int, sel string) ovBlock {
	labelW := labelWidth(d, width)
	parts := m.layoutParts(d, width, height, labelW)
	paid := allocate(d, parts, height)
	var out ovBlock
	for si, s := range d.sections {
		if !paid[si] {
			continue
		}
		out.add(ovBlock{lines: []string{m.sectionTitle(s.title, width)}})
		for _, p := range parts {
			if p.sec == si && p.got > 0 {
				out.add(m.groupBlock(s.groups[p.grp], p, width, labelW, sel))
			}
		}
	}
	return out
}

// layoutParts measures every group of every section: the lines it takes at the least and at the most.
func (m *Model) layoutParts(d ovData, width, height, labelW int) []ovPart {
	var parts []ovPart
	for si, s := range d.sections {
		for gi, g := range s.groups {
			p := ovPart{sec: si, grp: gi}
			switch g.kind {
			case ovUsage:
				p.cards, p.notes = m.usageCards(width)
				p.hi = m.cardsHeight(p.cards, width) + len(p.notes)
				p.lo = min(p.hi, max(height-3, 1))
			case ovCards:
				p.hi = m.cardsHeight(g.cards, width)
				p.lo = p.hi
			case ovRevert:
				p.hi = 1 + len(m.revertExplain(g.title, width))
				for _, h := range m.lineHeights(g.lines, len(g.lines), width, labelW) {
					p.hi += h
				}
				p.lo = p.hi
			default:
				heights := m.lineHeights(g.lines, max(height, 1), width, labelW)
				for _, h := range heights {
					p.hi += h
				}
				first := 1
				if len(heights) > 0 {
					first = heights[0]
				}
				if g.title != "" {
					p.hi = 1 + max(p.hi, 1)
					first++
				}
				p.lo = min(first, p.hi)
			}
			parts = append(parts, p)
		}
	}
	return parts
}

// allocate gives the groups their lines: first the least each needs, in the order of the ranks, until one does not
// fit, then what is left up to the most each takes. It returns which sections got a title.
func allocate(d ovData, parts []ovPart, height int) []bool {
	order := make([]int, len(parts))
	for i := range order {
		order[i] = i
	}
	rank := func(i int) int { return d.sections[parts[i].sec].groups[parts[i].grp].rank }
	slices.SortStableFunc(order, func(a, b int) int { return rank(a) - rank(b) })
	room := height
	paid := make([]bool, len(d.sections))
	for _, i := range order {
		p := &parts[i]
		cost := 0
		if !paid[p.sec] {
			cost = 1
		}
		switch d.sections[p.sec].groups[p.grp].kind {
		case ovUsage:
			// The load is never given up whole: at the least its section title stays.
			p.got, paid[p.sec] = max(min(p.lo, room-cost), 0), true
			room -= p.got + cost
			continue
		case ovRevert:
			p.lo = min(p.lo, room-cost)
		}
		if p.lo < 1 || room < p.lo+cost {
			break
		}
		p.got, paid[p.sec] = p.lo, true
		room -= p.lo + cost
	}
	for _, i := range order {
		if p := &parts[i]; p.got > 0 {
			n := min(room, p.hi-p.got)
			p.got, room = p.got+n, room-n
		}
	}
	return paid
}

// lineHeights is the number of lines each of the first most lines of a group takes. More lines than the screen has
// change nothing in the layout, and a host may have a thousand stacks that need attention.
func (m *Model) lineHeights(lines []ovLine, most, width, labelW int) []int {
	midW := midWidth(lines)
	lines = lines[:min(len(lines), most)]
	out := make([]int, len(lines))
	for i, l := range lines {
		out[i] = len(m.lineRows(l, false, labelW, midW, width))
	}
	return out
}

// groupBlock draws a group in the lines it got.
func (m *Model) groupBlock(g ovGroup, p ovPart, width, labelW int, sel string) ovBlock {
	switch g.kind {
	case ovUsage:
		return m.usageBlock(p, width, labelW, sel)
	case ovCards:
		return m.cardsBlock(g.cards, width, sel)
	case ovRevert:
		return m.revertBlock(g.title, g.lines, p.got, width, labelW, sel)
	}
	rows := p.got
	if g.title != "" {
		rows--
	}
	return m.lineSection(g.title, g.empty, g.lines, rows, width, labelW, sel)
}

// usageBlock draws the load in the lines it got: whole rows of cards, or a line per value where that shows more of
// the values.
func (m *Model) usageBlock(p ovPart, width, labelW int, sel string) ovBlock {
	rows, shown := 0, 0
	if len(p.cards) > 0 {
		h := cardHeight(p.cards)
		per, all := m.cardGrid(p.cards, width)
		rows = min(p.got/h, all)
		shown = min(rows*per, len(p.cards))
	}
	b := m.cardsBlock(p.cards[:shown], width, sel)
	if fit := min(len(p.cards), p.got); shown < fit {
		b = ovBlock{}
		for i, c := range p.cards[:fit] {
			key := "card:" + c.key
			line := ovLine{label: c.title, word: c.value, tone: c.tone}
			b.lines = append(b.lines, m.lineRows(line, sel == key, labelW, 0, width)[0])
			b.items = append(b.items, ovItem{key: key, area: c.area, rect: kittui.Rect{Y: i, Width: width, Height: 1}})
		}
	}
	b.lines = append(b.lines, p.notes[:max(min(len(p.notes), p.got-len(b.lines)), 0)]...)
	return b
}

// sectionTitle is the title of an area, with a rule to the end of the line so that it reads apart from the titles
// of the groups below it without colour.
func (m *Model) sectionTitle(title kittui.TextID, width int) string {
	text := m.text.Lookup(title)
	rule := max(width-lipgloss.Width(text)-3, 0)
	return "  " + m.styles.Render(kittui.StyleTitle, text) + " " + m.styles.Render(kittui.StyleBorder, strings.Repeat("─", rule))
}
