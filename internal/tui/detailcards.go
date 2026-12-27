package tui

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// detailCard is a card of the stack shown; its ID tells the stacks apart, so what was folded stays with each.
func (m *Model) detailCard(cause string, kind kittui.NoticeKind, title kittui.TextID, text string) tuiparts.Card {
	return tuiparts.Card{ID: fmt.Sprintf("detail.%s %q %q", cause, m.detail.engine, m.detail.stack), Kind: kind,
		Title: m.text.Lookup(title), Text: text}
}

// detailCards are what asks the person to act on the stack shown and what the page could not read.
func (m *Model) detailCards(r stackRow) []tuiparts.Card {
	t := m.text
	var cards []tuiparts.Card
	add := func(c tuiparts.Card) { cards = append(cards, c) }
	if f := m.failureOf(r.engine, r.name); f != nil {
		text := m.failureText(*f)
		if reason := m.failureReason(*f); reason != "" {
			text += "\n" + reason
		}
		add(offer(m.detailCard("failure", kittui.NoticeError, textCardStkFailure, text+"\n"+t.Lookup(textCardStkFailureDo)),
			m.detailButtons(), actContainerLogs))
	}
	if rep := m.repairOf(r.engine, r.name); rep != nil && rep.Halted != nil {
		add(m.detailCard("repair", kittui.NoticeError, textCardStkRepair,
			t.Lookup(textCardStkRepairDo, rep.Halted.Since.In(m.loc).Format(lastRunLayout), rep.Attempts, rep.Max)))
	}
	if c, ok := m.stoppedCard(r); ok {
		add(c)
	}
	if c, ok := m.stoppedOutsideCard(r); ok {
		add(c)
	}
	cards = append(cards, m.findingCards(r)...)
	cards = append(cards, m.stackStateCards(r)...)
	if errs := m.detailReadErrors(); len(errs) > 0 {
		c := m.detailCard("read", kittui.NoticeError, textCardStkRead, strings.Join(errs, "\n"))
		c.Button = reloadButton()
		add(c)
	}
	return cards
}

// stackStateCards say what the sections below could not check or warn about.
func (m *Model) stackStateCards(r stackRow) []tuiparts.Card {
	t := m.text
	var cards []tuiparts.Card
	add := func(c tuiparts.Card) { cards = append(cards, c) }
	if _, checkErr := m.versionItems(r.engine, r.name); checkErr != "" {
		add(offer(m.detailCard("versions", kittui.NoticeWarning, textCardStkVersions, t.Lookup(textAvailError)+": "+checkErr), m.detailButtons(), actCheck))
	}
	if d := &m.detail; d.sizes.loaded && len(d.sizes.res.Sizes) > 0 && d.sizes.res.Sizes[0].Low {
		add(m.detailCard("size", kittui.NoticeWarning, textCardStkSize, t.Lookup(textCardStkSizeDo)))
	}
	if d := &m.detail; d.gr.loaded && d.grants.Problem != "" {
		add(m.detailCard("grants", kittui.NoticeWarning, textCardStkGrants, t.Lookup(textCardStkGrantsDo, d.grants.Problem)))
	}
	if n := &m.detail.net; n.part.loaded && n.res.Problem != "" {
		c := m.detailCard("network", kittui.NoticeWarning, textCardStkNet, n.res.Problem)
		// One way to change the join is offered, several are left to the keys.
		if hints := m.networkHints(); len(hints) == 1 {
			c = offer(c, hints, hints[0].Action)
		}
		add(c)
	}
	if m.majorShown() && m.majorUnread() {
		add(reloadable(m.detailCard("major", kittui.NoticeWarning, textCardStkMajor, t.Lookup(textMajorUnread))))
	}
	return cards
}

// findingCards are what a person has to add for the stack: data directories and open ports.
func (m *Model) findingCards(r stackRow) []tuiparts.Card {
	t := m.text
	var cards []tuiparts.Card
	add := func(c tuiparts.Card) { cards = append(cards, c) }
	if f, ok := m.dataDirFinding(r.name); ok {
		lines := make([]string, 0, len(f.Dirs)+1)
		for _, d := range f.Dirs {
			lines = append(lines, dirText(t, d))
		}
		c := m.detailCard("dirs", kittui.NoticeWarning, textCardStkDirs, strings.Join(append(lines, t.Lookup(textDataDirsHint)), "\n"))
		add(offer(c, m.detailButtons(), actDataDirs))
	}
	if len(r.blocked) > 0 {
		var lines []string
		for _, n := range r.blocked {
			lines = append(lines, t.Lookup(textBlockedPortLine, n))
		}
		c := m.detailCard("ports", kittui.NoticeWarning, textCardStkPorts, strings.Join(append(lines, t.Lookup(textBlockedPortHint)), "\n"))
		add(offer(c, m.detailButtons(), actOpenPort))
	}
	return cards
}

// majorUnread says whether the notes of a major version were not read.
func (m *Model) majorUnread() bool {
	d := &m.detail
	if !d.mj.loaded || d.major.Checked.IsZero() {
		return false
	}
	for _, it := range d.major.Items {
		if len(it.Releases) == 0 {
			return true
		}
	}
	return false
}

// detailReadErrors are the parts of the stack shown that could not be read, a line each.
func (m *Model) detailReadErrors() []string {
	d, t := &m.detail, m.text
	var out []string
	for _, p := range []struct {
		label kittui.TextID
		p     part
	}{{textDetailChangelog, d.cl}, {textDetailSecrets, d.sec}, {textDetailBackups, d.bk}, {textDetailGrants, d.gr},
		{textDetailHooks, d.hk}, {textDetailMajor, d.mj}, {textDetailNetwork, d.net.part}} {
		if p.p.err != nil {
			out = append(out, t.Lookup(p.label)+": "+m.cardError(p.p.err))
		}
	}
	if m.ct.err != nil {
		out = append(out, t.Lookup(textDetailContainers)+": "+m.containerErrorText(m.ct.err))
	}
	return out
}

// stoppedCard is the mark of a stack stopped through qhost, since when, and how to lift it.
func (m *Model) stoppedCard(r stackRow) (tuiparts.Card, bool) {
	if r.state != stateStopped {
		return tuiparts.Card{}, false
	}
	t := m.text
	var lines []string
	for i, st := range m.snap.status.Engine.Stacks {
		if st.Name == r.name && inEngine(st.Engine, r.engine) && st.Stopped != nil && primary(m.snap.status.Engine.Stacks, i) && !st.Stopped.Since.IsZero() {
			lines = []string{t.Lookup(textStoppedSince, st.Stopped.Since.In(m.loc).Format(lastRunLayout))}
		}
	}
	for _, h := range m.snap.handovers.Handovers {
		if h.Side == control.HandoverSource && h.Stack == r.name && inEngine(h.Engine, r.engine) && !handoverEnded(h.State) && h.State != control.HandoverExportProposed {
			lines = append(lines, t.Lookup(textHovStopped, proposalShort(h.Peer), h.State))
			break
		}
	}
	return m.detailCard("stopped", kittui.NoticeWarning, textDetailStopped, strings.Join(append(lines, t.Lookup(textStoppedHint)), "\n")), true
}

// stoppedOutsideCard is the mark of containers stopped or removed outside qhost: since when, which, and how to bring
// them back.
func (m *Model) stoppedOutsideCard(r stackRow) (tuiparts.Card, bool) {
	o := r.outside
	if o == nil {
		return tuiparts.Card{}, false
	}
	t := m.text
	hint := textStoppedOutsideRest
	if o.Whole {
		hint = textStoppedOutsideHint
	}
	lines := []string{outsideSince(t, o, m.loc)}
	for _, c := range o.Containers {
		name := c.Name
		if name == "" {
			name = c.Service
		}
		if c.Removed {
			name = t.Lookup(textStoppedOutsideRemoved, name)
		}
		lines = append(lines, name)
	}
	return m.detailCard("outside", kittui.NoticeWarning, textDetailStoppedOutside, strings.Join(append(lines, t.Lookup(hint)), "\n")), true
}

// carded is the style of a line that a card above already stands for: calm on the stack shown, else as given.
func (m *Model) carded(style kittui.TextStyle) kittui.TextStyle {
	if m.detail.carding {
		return kittui.StyleHint
	}
	return style
}
