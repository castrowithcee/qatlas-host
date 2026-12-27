package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The three lists of proposals (Overview, Host and Deployment) share the rows they decide on and what comes after a
// decision: the next open proposal of the list, in the order and filtering it was shown.

// propRef names a proposal by the service that stores it, since two services may give the same ID.
type propRef struct {
	host   bool
	engine string // the engine of the deploy service; empty for the host service and a host with one engine
	id     string
}

// propDecision is the decision under way: the proposal, the page it was taken on and the others of the list in the
// order to go on with. done is set once the decision was carried out; a cancelled one never is.
type propDecision struct {
	ref   propRef
	area  kittui.AreaID
	page  systemPage
	order []propRef
	done  bool
}

// proposalsPage says one of the two pages whose proposals open in the view of the deploy service is shown.
func (m *Model) proposalsPage() bool { return m.area == areaProposals || m.area == areaInbox }

// proposalsKey gives a key to the list of that page and opens the row it chooses.
func (m *Model) proposalsKey(msg tea.KeyPressMsg) tea.Cmd {
	open, handled := m.pageList().Update(msg)
	m.topEdge(handled, msg)
	if m.area == areaInbox {
		return m.openInboxRow(open)
	}
	return m.openProposal(open)
}

func (m *Model) proposalsPageButtons() []kittui.Hint {
	switch {
	case m.pv.open:
		return m.proposalButtons()
	case m.area == areaInbox:
		return append(m.inboxDecisions(), m.inboxFilterHints()...)
	}
	return m.batchHints()
}

func (m *Model) proposalsPageAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch {
	case m.area == areaInbox:
		return m.inboxAction(id)
	case m.pv.open:
		return m.proposalAction(id)
	}
	if act := m.tickedAction(id); act != nil {
		return act(), true
	}
	return nil, false
}

// submitProposalForm carries out the forms of the pages of proposals.
func (m *Model) submitProposalForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formPropFilter:
		return m.submitInboxFilter(v)
	case formBatchReject:
		return m.submitBatchReason(f, strings.TrimSpace(v["reason"].Text))
	case formProposalReject:
		return m.submitProposalReject(f, strings.TrimSpace(v["reason"].Text))
	}
	return m.submitProposalSecrets(f, v)
}

// decideShown notes a decision about the open proposal; a handover is not one.
func (m *Model) decideShown() {
	if m.pv.open && m.pv.hov == "" {
		m.decide(propRef{engine: m.pv.src, id: m.pv.id})
	}
}

// readDecided notes a carried out decision and reads the proposal shown again.
func (m *Model) readDecided() tea.Cmd {
	m.decided()
	return m.readProposal()
}

// pageList is the list of proposals of the page shown, nil on any other page.
func (m *Model) pageList() *kittui.List {
	switch {
	case m.area == areaInbox:
		return m.inbox.list
	case m.area == areaProposals:
		return m.propList
	case m.area == areaSystem && m.sys.page == pageProposals:
		return m.sys.prop.list
	}
	return nil
}

// proposalRow is the proposal of the row id of the list of the page; ok is false for a row without one.
func (m *Model) proposalRow(id kittui.ItemID) (propRef, control.ProposalInfo, bool) {
	switch m.area {
	case areaInbox:
		r, ok := m.inbox.rows[id]
		return r.ref, r.info, ok
	case areaProposals:
		p, ok := m.propByID[id]
		return propRef{engine: p.Engine, id: p.ID}, p, ok
	}
	p, ok := m.sys.prop.byID[id]
	return propRef{host: true, id: p.ID}, p, ok
}

// shownRefs are the proposals of the list of the page as it shows them.
func (m *Model) shownRefs() []propRef {
	l := m.pageList()
	if l == nil {
		return nil
	}
	var out []propRef
	for _, id := range l.Shown() {
		if ref, _, ok := m.proposalRow(id); ok {
			out = append(out, ref)
		}
	}
	return out
}

// decide notes that a decision about ref starts on the page shown.
func (m *Model) decide(ref propRef) {
	order := m.shownRefs()
	if i := slices.Index(order, ref); i >= 0 {
		order = append(slices.Clone(order[i+1:]), order[:i]...)
	}
	m.decision = &propDecision{ref: ref, area: m.area, page: m.sys.page, order: order}
}

// decided notes that the decision under way was carried out.
func (m *Model) decided() {
	if m.decision != nil {
		m.decision.done = true
	}
}

// proposalIsOpen says ref is open in the list read last.
func (m *Model) proposalIsOpen(ref propRef) bool {
	list := m.prop.list
	if ref.host {
		list = m.sys.prop.items
	}
	return slices.ContainsFunc(list, func(p control.ProposalInfo) bool {
		return p.ID == ref.id && (ref.host || p.Engine == ref.engine) && p.State == control.ProposalOpen
	})
}

// advanceProposal opens the next open proposal after a decision, once its result was read and nothing else is on the
// screen. Without another one the view closes and a message says so.
func (m *Model) advanceProposal() tea.Cmd {
	d := m.decision
	if d == nil || !d.done || m.modal != nil || m.set.form != nil || m.set.busy || m.loading || m.stale {
		return nil
	}
	if d.area != m.area || d.area == areaSystem && d.page != m.sys.page {
		m.decision = nil
		return nil
	}
	if d.area == areaSecurity {
		// A countermeasure approved at its suspicion is not followed by another proposal.
		m.decision = nil
		return m.readAnomalies()
	}
	if wait, cmd := m.awaitProposals(d.ref); wait {
		return cmd
	}
	m.decision = nil
	if m.proposalIsOpen(d.ref) {
		return nil // turned away for now: the proposal stays in front of the person
	}
	return m.showNextProposal(d)
}

// awaitProposals says whether the list of the service of ref is not read yet, with the read it needs. A list that
// cannot be read ends the decision.
func (m *Model) awaitProposals(ref propRef) (bool, tea.Cmd) {
	switch p := &m.sys.prop; {
	case ref.host && p.reading:
		return true, nil
	case ref.host && p.stale:
		return true, m.readHostProposals()
	case ref.host && p.err != nil, !ref.host && (m.prop.err != nil || m.down != downNone):
		m.decision = nil
		return true, nil
	}
	return false, nil
}

// showNextProposal opens the first open proposal after the one of d, or closes the view and says that none is left.
func (m *Model) showNextProposal(d *propDecision) tea.Cmd {
	for _, ref := range append(d.order, m.shownRefs()...) {
		if ref != d.ref && m.proposalIsOpen(ref) {
			return m.showProposalRef(ref)
		}
	}
	if m.pv.open {
		m.pv = proposalView{gen: m.pv.gen}
	}
	m.join(kittui.MessageResult, m.text.Lookup(textPropNoneLeft))
	return nil
}

// showProposalRef marks the row of ref in the list and opens its view.
func (m *Model) showProposalRef(ref propRef) tea.Cmd {
	if l := m.pageList(); l != nil {
		for _, id := range l.Shown() {
			if r, _, ok := m.proposalRow(id); ok && r == ref {
				l.Select(id)
			}
		}
	}
	if ref.host {
		return m.readHostProposal(ref.id, false)
	}
	for _, p := range m.prop.list {
		if p.ID == ref.id && p.Engine == ref.engine {
			return m.showProposal(p)
		}
	}
	return nil
}

// hostDecisionHints are the keys that decide the proposal info of the host in a list.
func (m *Model) hostDecisionHints(info control.ProposalInfo) []kittui.Hint {
	if info.State != control.ProposalOpen {
		return nil
	}
	var out []kittui.Hint
	switch {
	case info.Kind != control.ProposalKindCommand:
		out = append(out, pageButton(actApprove, textKeyApprove))
	case m.free.enabled:
		out = append(out, pageButton(actApprove, textFreeKeyRun))
	}
	return append(out, pageButton(actReject, textKeyReject))
}

// askHostApprove reads the proposal info again and goes on to its approval.
func (m *Model) askHostApprove(info control.ProposalInfo) tea.Cmd {
	if info.State != control.ProposalOpen {
		m.info(m.text.Lookup(textPropNotOpen))
		return nil
	}
	if info.Kind == control.ProposalKindCommand && !m.free.enabled {
		m.info(m.text.Lookup(textFreeSwitchOff))
		return nil
	}
	return m.readHostProposal(info.ID, true)
}

// askHostReject asks to reject the proposal info of the host.
func (m *Model) askHostReject(info control.ProposalInfo) tea.Cmd {
	if info.State != control.ProposalOpen {
		m.info(m.text.Lookup(textPropNotOpen))
		return nil
	}
	t, id := m.text, info.ID
	m.decide(propRef{host: true, id: id})
	m.askChange(t.Lookup(textAskProposalReject, kittui.Escape(proposalShort(id))), t.Lookup(textWhatHostPropReject), false, false, nil,
		[]string{"qhost proposal reject " + id}, func() tea.Cmd { return m.runHostProposalReject(id) }, nil)
	return nil
}
