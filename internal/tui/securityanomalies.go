package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The Unusual activity page lists what the security watch of the host service found: the open suspicions of a
// break-in, then the open findings, then the history. The list is read from the host service, which an administrator
// may do without root. Every change (mark as known, clear a suspicion, compare the programs) runs `sudo qhost host
// security ...` after the question with the exact command.

// AnomalyReader reads the anomalies of the security watch from the host service. A HostProposals that also implements
// it makes the page show them; HostChannel does.
type AnomalyReader interface {
	Anomalies(ctx context.Context) (control.HostSecurityResult, error)
}

func (h *HostChannel) Anomalies(ctx context.Context) (res control.HostSecurityResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostSecurityCommand, control.HostSecurityArgs{}, &res)
	return res, err
}

// anomalyState is what the page holds. gen separates the answer of a read that was overtaken.
type anomalyState struct {
	list    *kittui.List
	byID    map[kittui.ItemID]anomalyRow
	res     control.HostSecurityResult
	gen     int
	read    bool
	reading bool
	// problem is why the last read failed, in words; empty while it did not.
	problem string
}

type anomaliesMsg struct {
	gen int
	res control.HostSecurityResult
	err error
}

func (msg anomaliesMsg) applyTo(m *Model) { m.applyAnomalies(msg) }

func newAnomalyList(keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	no, breakIn := text.Lookup(textNo), text.Lookup(textAnoSuspicion)
	findings := []string{text.Lookup(textAnoFinding + "unit"), text.Lookup(textAnoFinding + "cron"),
		text.Lookup(textAnoFinding + "root-account"), text.Lookup(textAnoFinding + "preload"), text.Lookup(textAnoProgram)}
	for _, kind := range []string{"new", "changed", "deleted"} {
		findings = append(findings, text.Lookup(textAnoFileKind+kittui.TextID(kind)))
	}
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{
		{Title: textColTime}, {Title: textAnoColWhat, Tone: func(cell string) kittui.TextStyle {
			switch {
			case cell == breakIn:
				return kittui.StyleFail
			case slices.Contains(findings, cell):
				return kittui.StyleWarn
			}
			return kittui.StyleText
		}}, {Title: textColUser},
		{Title: textAnoColFrom, Flex: true},
		{Title: textAnoColKnown, Tone: func(cell string) kittui.TextStyle {
			if cell == no {
				return kittui.StyleWarn
			}
			return kittui.StyleText
		}}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textAnoEmpty}, keys, text)
	if err != nil {
		return nil, err
	}
	l.SetFocused(true)
	return l, nil
}

// showAnomalies reads the page when it opens and nothing was read yet.
func (m *Model) showAnomalies() tea.Cmd {
	if m.sec.an.read {
		return nil
	}
	return m.readAnomalies()
}

// readAnomalies reads the list off the event loop.
func (m *Model) readAnomalies() tea.Cmd {
	p := &m.sec.an
	r, ok := m.hostProps.(AnomalyReader)
	if !ok {
		p.problem = m.text.Lookup(textAnoNoChannel)
		return nil
	}
	if p.list == nil {
		l, err := newAnomalyList(m.keys.Page(onAnomalies), m.text)
		if err != nil {
			p.problem = m.hostCause(err)
			return nil
		}
		p.list, p.byID = l, map[kittui.ItemID]anomalyRow{}
	}
	p.gen++
	p.reading = true
	gen, ctx := p.gen, m.ctx
	return func() tea.Msg {
		res, err := r.Anomalies(ctx)
		return anomaliesMsg{gen: gen, res: res, err: err}
	}
}

func (m *Model) applyAnomalies(msg anomaliesMsg) {
	p := &m.sec.an
	if msg.gen != p.gen {
		return
	}
	p.reading = false
	if msg.err != nil {
		p.problem = m.hostCause(msg.err)
		return
	}
	p.problem, p.read, p.res = "", true, msg.res
	m.setAnomalyRows()
}

// securityList is the list of the page shown, nil where the page has none.
func (m *Model) securityList() *kittui.List {
	if m.bansShown() {
		if m.sec.bn.read && m.sec.bn.list != nil {
			return m.sec.bn.list
		}
		return nil
	}
	if m.sec.page != secAnomalies || !m.sec.an.read || m.sec.an.list == nil {
		return nil
	}
	return m.sec.an.list
}

// anomaliesView draws the page: the list, and under it the marked entry, the last comparison of the program files and
// what the watch does, while there is room.
func (m *Model) anomaliesView(width, height int) string {
	p, t := &m.sec.an, m.text
	if !p.read {
		var lines []string
		switch {
		case p.problem != "":
			lines = m.cardsAbove(nil, []tuiparts.Card{m.failedCard("anomalies.failed", t.Lookup(textCardAnoFailed), p.problem, false)}, nil, width, height)
		case p.reading:
			lines = []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textSecReading), width)}
		default:
			lines = []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textFwNotRead), width)}
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}
	return m.cardsOver(p.list, slices.Concat(m.reactionCards(), m.checkCards(), m.fileCheckCards()), width, height, func(height int) string {
		// Whether the host acts by itself stays in view; the other notes give way to the list first.
		reaction := m.reactionLines(width)
		note := append(reaction, m.anomalyNotes(width, height-minListRows-len(reaction))...)
		view := m.listView(p.list, width, max(height-len(note), 1), 0)
		return strings.Join(append([]string{view}, note...), "\n")
	})
}

// anomalyNotes are the lines under the list in at most room lines: the comparison of the program files and the look for
// changed system files stay longest, then the marked entry, then what the watch does. A block that does not fit is left
// out whole.
func (m *Model) anomalyNotes(width, room int) []string {
	check, files := m.programCheckLines(width), m.fileCheckLines(width)
	marked := m.markedAnomalyLines(width)
	explain := m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(textAnoExplain), width)
	fits := func(block []string) []string {
		if len(block) == 0 || len(block)+1 > room {
			return nil
		}
		room -= len(block) + 1
		return append([]string{""}, block...)
	}
	// What was done and what is not proposed come first: they are what to look at now.
	if r, ok := m.markedAnomalyRow(); ok && r.suspicion != nil && len(r.suspicion.Gaps)+len(r.suspicion.Reactions) > 0 {
		marked, check, files = fits(marked), fits(check), fits(files)
		explain = fits(explain)
	} else {
		check, files, marked, explain = fits(check), fits(files), fits(marked), fits(explain)
	}
	return slices.Concat(marked, check, files, explain)
}

// anomaliesFooter is the key line of the page.
func (m *Model) anomaliesFooter(common []kittui.Hint) []kittui.Hint {
	p := &m.sec.an
	if !p.read {
		return common
	}
	if p.list.Searching() {
		return m.listFooter(p.list, len(p.byID), textKeyKnown, nil)
	}
	own := m.anomalyHints()
	if len(p.byID) > 0 {
		own = append(own, kittui.Hint{Action: actSearch, Label: kittui.TextKeySearch, Priority: 1})
	}
	return append(own, common...)
}

// The System and Security areas share the keys of a list page; these route to the one that is shown.

// onSystemLists says whether the area shown takes its keys the way the System area does.
func (m *Model) onSystemLists() bool { return m.area == areaSystem || m.area == areaSecurity }

func (m *Model) sectionInput() kittui.InputFocus {
	if m.area != areaSecurity {
		return m.systemInput()
	}
	if l := m.securityList(); l != nil {
		return l.Input()
	}
	return kittui.InputNavigation
}

func (m *Model) sectionTyped(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.area != areaSecurity {
		return m.systemTyped(msg)
	}
	l := m.securityList()
	if l == nil {
		return nil, false
	}
	_, handled := l.Update(msg)
	return nil, handled
}

func (m *Model) sectionBack(msg tea.KeyPressMsg) tea.Cmd {
	if m.area != areaSecurity {
		return m.systemBack(msg)
	}
	if l := m.securityList(); l != nil {
		m.back(l, msg)
	} else if m.fwSectionsShown() && m.focus() == kittui.ZoneRows {
		m.setZone(m.above())
	}
	return nil
}
