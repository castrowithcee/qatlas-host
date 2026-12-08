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
	ovRevert               // the changes that wait for a confirmation, with what happens without it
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

// ovPart is a group placed in the layout: its lines at the least and at the most, and the lines it got.
type ovPart struct {
	sec, grp int
	lo, hi   int
	got      int
	usage    []string
}

// overviewLayout stacks the sections in the order of the areas, each under its title. A small terminal gives up
// groups from the highest rank down, whatever the section: the runs, the services, the cards, then what needs
// attention. The load stays longest and gives up lines only to leave the title of its section and one line.
func (m *Model) overviewLayout(d ovData, width, height int, sel string) ovBlock {
	parts := m.layoutParts(d, width, height)
	paid := allocate(d, parts, height)
	var out ovBlock
	for si, s := range d.sections {
		if !paid[si] {
			continue
		}
		out.add(ovBlock{lines: []string{m.sectionTitle(s.title, width)}})
		for _, p := range parts {
			if p.sec == si && p.got > 0 {
				out.add(m.groupBlock(s.groups[p.grp], p, width, sel))
			}
		}
	}
	return out
}

// layoutParts measures every group of every section: the lines it takes at the least and at the most.
func (m *Model) layoutParts(d ovData, width, height int) []ovPart {
	var parts []ovPart
	for si, s := range d.sections {
		for gi, g := range s.groups {
			p := ovPart{sec: si, grp: gi}
			switch g.kind {
			case ovUsage:
				p.usage = m.usageSection(width)
				p.hi, p.lo = len(p.usage), min(len(p.usage), max(height-3, 1))
			case ovCards:
				p.hi = m.cardsHeight(g.cards, width)
				p.lo = p.hi
			case ovRevert:
				p.hi = 1 + len(m.revertExplain(width)) + len(g.lines)
				p.lo = p.hi
			default:
				p.hi = len(g.lines)
				if g.title != "" {
					p.hi = 1 + max(len(g.lines), 1)
				}
				p.lo = min(2, p.hi)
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

// groupBlock draws a group in the lines it got.
func (m *Model) groupBlock(g ovGroup, p ovPart, width int, sel string) ovBlock {
	switch g.kind {
	case ovUsage:
		return ovBlock{lines: p.usage[:p.got]}
	case ovCards:
		return m.cardsBlock(g.cards, width, sel)
	case ovRevert:
		return m.revertBlock(g.lines, p.got, width, sel)
	}
	rows := p.got
	if g.title != "" {
		rows--
	}
	return m.lineSection(g.title, g.empty, g.lines, rows, width, sel)
}

// sectionTitle is the title of an area, with a rule to the end of the line so that it reads apart from the titles
// of the groups below it without colour.
func (m *Model) sectionTitle(title kittui.TextID, width int) string {
	text := m.text.Lookup(title)
	rule := max(width-lipgloss.Width(text)-3, 0)
	return "  " + m.styles.Render(kittui.StyleTitle, text) + " " + strings.Repeat("─", rule)
}
