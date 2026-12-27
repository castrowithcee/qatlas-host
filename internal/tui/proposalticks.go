package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Open proposals can be ticked on the three lists to be decided together. Each page keeps its own ticks, by the
// proposal and not by the row, with the fingerprint the proposal had when it was ticked: a later read of the list
// never replaces it, and a proposal that is no longer open loses its tick.

// tickPageHost is the key of the ticks of Host > Proposals; the other pages use their area.
const tickPageHost = "host"

// tickPage is the key of the ticks of the list shown; empty on any other page.
func (m *Model) tickPage() string {
	switch {
	case m.area == areaInbox, m.area == areaProposals:
		return string(m.area)
	case m.area == areaSystem && m.sys.page == pageProposals:
		return tickPageHost
	case m.area == areaSecurity && m.sec.page == secAnomalies:
		return anomaliesTickPage
	}
	return ""
}

// tickList is the list of a page, its rows and its proposals in the order of the list.
func (m *Model) tickList(page string) (l *kittui.List, rows map[kittui.ItemID]inboxRow, all []inboxRow) {
	rows = map[kittui.ItemID]inboxRow{}
	switch page {
	case string(areaInbox):
		return m.inbox.list, m.inbox.rows, m.inbox.all
	case string(areaProposals):
		for id, p := range m.propByID {
			rows[id] = inboxRow{ref: propRef{engine: p.Engine, id: p.ID}, info: p}
		}
		for _, p := range m.prop.list {
			all = append(all, inboxRow{ref: propRef{engine: p.Engine, id: p.ID}, info: p})
		}
		return m.propList, rows, all
	case tickPageHost:
		for id, p := range m.sys.prop.byID {
			rows[id] = inboxRow{ref: propRef{host: true, id: p.ID}, info: p}
		}
		for _, p := range m.sys.prop.items {
			all = append(all, inboxRow{ref: propRef{host: true, id: p.ID}, info: p})
		}
		return m.sys.prop.list, rows, all
	}
	return nil, nil, nil
}

// applyTicks drops the ticks of proposals that are not open any more and marks the others in the list. It runs
// after every fill of a list, since the list itself keeps ticks by row.
func (m *Model) applyTicks(page string) {
	l, rows, all := m.tickList(page)
	if l == nil {
		return
	}
	ticks := m.ticks[page]
	for ref := range ticks {
		if !slices.ContainsFunc(all, func(r inboxRow) bool { return r.ref == ref && r.info.State == control.ProposalOpen }) {
			delete(ticks, ref)
		}
	}
	var ids []kittui.ItemID
	for _, id := range l.Shown() {
		if _, ok := ticks[rows[id].ref]; ok {
			ids = append(ids, id)
		}
	}
	// A typed filter hides rows from Shown; their ticks are kept by the list itself.
	for _, id := range l.Ticked() {
		if _, ok := ticks[rows[id].ref]; ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	_ = l.SetTicked(ids)
}

// syncTicks takes what the person ticked in the list shown; only an open proposal keeps its tick.
func (m *Model) syncTicks() {
	page := m.tickPage()
	l, rows, _ := m.tickList(page)
	if l == nil {
		return
	}
	ticked := l.Ticked()
	// A row without a proposal, as a handover, takes no tick.
	refused := slices.ContainsFunc(ticked, func(id kittui.ItemID) bool { _, ok := rows[id]; return !ok })
	for id, r := range rows {
		_, had := m.ticks[page][r.ref]
		switch on := slices.Contains(ticked, id); {
		case on && !had && r.info.State != control.ProposalOpen:
			refused = true
		case on && !had && aloneKinds[r.info.Kind].tick != "":
			refused = true
			m.info(m.text.Lookup(aloneKinds[r.info.Kind].tick))
		case on && !had:
			if m.ticks[page] == nil {
				m.ticks[page] = map[propRef]string{}
			}
			m.ticks[page][r.ref] = r.info.Fingerprint
		case !on && had:
			delete(m.ticks[page], r.ref)
		}
	}
	if refused {
		m.applyTicks(page)
	}
}

// tickSeen is syncTicks in the chain of commands after a message.
func (m *Model) tickSeen() tea.Cmd {
	m.syncTicks()
	return nil
}

// tickedCount is the number of ticked proposals of the list shown, with those its filter hides.
func (m *Model) tickedCount() int { return len(m.ticks[m.tickPage()]) }

// tickedHead is the line above a list with ticks. It blocks nothing.
func (m *Model) tickedHead(width int) []string {
	n := m.tickedCount()
	if n == 0 {
		return nil
	}
	return []string{m.line(detailMargin, kittui.StyleWarn, m.text.Lookup(textTicked, n), width)}
}

// tickHint is the key that ticks a proposal.
func (m *Model) tickHint() kittui.Hint {
	return kittui.Hint{Action: actToggle, Label: textKeyTick, Priority: 1}
}

// tickedAction is the action of a key that decides the ticked proposals; nil without any.
func (m *Model) tickedAction(id kittui.ActionID) func() tea.Cmd {
	if m.tickedCount() == 0 || id != actApprove && id != actReject {
		return nil
	}
	return func() tea.Cmd { return m.batchStart(id) }
}

// batchHints are the keys that decide the ticked proposals together.
func (m *Model) batchHints() []kittui.Hint {
	if m.tickedCount() == 0 {
		return nil
	}
	return []kittui.Hint{pageButton(actApprove, textKeyApprove), pageButton(actReject, textKeyReject)}
}
