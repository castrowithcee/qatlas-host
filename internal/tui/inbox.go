package tui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Overview > Proposals is the one place with the proposals of the host service and of every deploy service. The
// interface merges them; no service bundles those of another. A proposal is viewed and decided as on the page of its
// area: a proposal of a deploy service in the view of Deployment > Proposals, one of the host in the sheet of
// Host > Proposals with the keys of its list.

// areaInbox is the screen of the sub-tab Proposals of the Overview.
const areaInbox kittui.AreaID = "inbox"

// formPropFilter is the choice of what the page of all proposals shows.
const formPropFilter formKind = 994

// Values of the filter; a sender is kept as senderPrefix and its name.
const (
	filterAll    = "all"
	filterHost   = "host"
	filterDeploy = "deploy"
	senderPrefix = "s:"
)

// inboxState is the page of all proposals.
type inboxState struct {
	list  *kittui.List
	tones map[string]kittui.TextStyle
	rows  map[kittui.ItemID]inboxRow
	// all are the rows before the filter.
	all []inboxRow
	// area and sender are the filter; empty shows everything.
	area, sender string
	// top is the first row; until both lists were read (settled) the cursor on it stays on the first row, since the
	// lists arrive one after the other.
	top     kittui.ItemID
	settled bool
}

type inboxRow struct {
	ref  propRef
	info control.ProposalInfo
}

func (m *Model) newInboxList(text kittui.Translator) (*kittui.List, error) {
	tone := func(cell string) kittui.TextStyle {
		if s, ok := m.inbox.tones[cell]; ok {
			return s
		}
		return kittui.StyleText
	}
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{
		{Title: textColArea}, {Title: textColKindHost, Tone: tone}, {Title: textColSubmitter}, {Title: textColReason, Flex: true},
		{Title: textColExpires}, {Title: textColState, Tone: tone}},
		Keys: stackListKeys(), Search: kittui.SearchByKey, Ticks: true, Empty: textInboxEmpty}, m.keys.Page(onInbox), text)
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

// newProposalLists are the lists of Deployment > Proposals and Overview > Proposals.
func (m *Model) newProposalLists(text kittui.Translator) (deploy, all *kittui.List, err error) {
	if deploy, err = m.newProposalList(text); err == nil {
		all, err = m.newInboxList(text)
	}
	return deploy, all, err
}

// inboxProposals are the proposals of both kinds of services, also those of a hidden Deployment: no other page
// shows them then.
func (m *Model) inboxProposals() []inboxRow {
	var rows []inboxRow
	for _, p := range m.sys.prop.items {
		rows = append(rows, inboxRow{ref: propRef{host: true, id: p.ID}, info: p})
	}
	for _, p := range m.prop.list {
		rows = append(rows, inboxRow{ref: propRef{engine: p.Engine, id: p.ID}, info: p})
	}
	return rows
}

// openInbox is the number of open proposals the page lists, without its filter.
func (m *Model) openInbox() int {
	n := 0
	for _, r := range m.inboxProposals() {
		if r.info.State == control.ProposalOpen {
			n++
		}
	}
	return n
}

// compareProposals puts the open ones first, the one that expires earlier on top; the others follow, newest first.
func compareProposals(a, b inboxRow) int {
	aOpen, bOpen := a.info.State == control.ProposalOpen, b.info.State == control.ProposalOpen
	switch {
	case aOpen != bOpen:
		if aOpen {
			return -1
		}
		return 1
	case !aOpen:
		return b.info.Submitted.Compare(a.info.Submitted)
	case a.info.Expires.IsZero() != b.info.Expires.IsZero():
		return cmp.Compare(btoi(a.info.Expires.IsZero()), btoi(b.info.Expires.IsZero()))
	}
	return a.info.Expires.Compare(b.info.Expires)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (m *Model) inboxAreaWord(ref propRef) string {
	if ref.host {
		return m.text.Lookup(textAreaHost)
	}
	word := m.text.Lookup(textAreaDeployment)
	if ref.engine != "" && m.multiEngine() {
		word += " (" + kittui.Escape(ref.engine) + ")"
	}
	return word
}

// fillInbox sets the rows of the page from both lists read last.
func (m *Model) fillInbox() {
	in := &m.inbox
	marked, _ := in.list.Selected()
	follow := !in.settled && marked == in.top
	clear(in.tones)
	clear(in.rows)
	in.all = m.inboxProposals()
	slices.SortStableFunc(in.all, compareProposals)
	shown := slices.DeleteFunc(slices.Clone(in.all), func(r inboxRow) bool { return !m.inboxMatches(r) })
	ids := make([]string, len(shown))
	for i, r := range shown {
		ids[i] = "d:" + r.ref.engine + ":" + r.ref.id
		if r.ref.host {
			ids[i] = "h:" + r.ref.id
		}
	}
	items := make([]kittui.ListItem, len(shown))
	for i, id := range uniqueIDs(ids) {
		r := shown[i]
		state, tone := m.proposalStateWord(r.info.State)
		in.tones[state] = tone
		kind := m.proposalKindWord(r.info.Kind)
		if r.info.Kind == control.ProposalKindCommand {
			in.tones[kind] = kittui.StyleWarn
		}
		items[i] = kittui.ListItem{ID: id, Cells: []string{m.inboxAreaWord(r.ref), kind, m.proposalSubmitter(r.info, false),
			m.reasonCell(r.info.Reason), m.proposalTime(r.info.Expires), state}}
		in.rows[id] = r
	}
	note, empty := m.inboxNote()
	in.list.SetNote(note, false)
	in.list.SetEmpty(m.text.Lookup(empty))
	if err := in.list.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
	in.top, in.settled = "", !m.inboxPending()
	if len(items) > 0 {
		in.top = items[0].ID
	}
	if follow {
		in.list.Select(in.top)
	}
	m.applyTicks(string(areaInbox))
}

// inboxPending says one of the two lists was not read yet.
func (m *Model) inboxPending() bool {
	return !m.sys.prop.read || m.deployShown() && !m.notSetUp && m.down == downNone && !m.prop.loaded
}

// inboxMatches says the filter of the page keeps the row.
func (m *Model) inboxMatches(r inboxRow) bool {
	switch {
	case m.inbox.area == filterHost && !r.ref.host, m.inbox.area == filterDeploy && r.ref.host:
		return false
	}
	return m.inbox.sender == "" || m.inbox.sender == m.proposalSubmitter(r.info, false)
}

// inboxNote names the filter in use and gives the sentence of an empty list.
func (m *Model) inboxNote() (note string, empty kittui.TextID) {
	in := &m.inbox
	if in.area == "" && in.sender == "" {
		return "", textInboxEmpty
	}
	var parts []string
	switch in.area {
	case filterHost:
		parts = append(parts, m.text.Lookup(textAreaHost))
	case filterDeploy:
		parts = append(parts, m.text.Lookup(textAreaDeployment))
	}
	if in.sender != "" {
		parts = append(parts, kittui.Escape(in.sender))
	}
	empty = textInboxEmpty
	if len(in.all) > 0 {
		empty = textInboxNoMatch
	}
	return m.text.Lookup(textInboxFiltered, strings.Join(parts, " · ")), empty
}

// silentServices are the sentences on the services that gave no proposals.
func (m *Model) silentServices() []string {
	t := m.text
	var out []string
	if err := m.sys.prop.err; err != nil {
		out = append(out, t.Lookup(textInboxHostDown, m.hostProposalError(err, textHostPropFailed)))
	}
	if !m.deployShown() || m.notSetUp {
		return out
	}
	switch {
	case m.down != downNone:
		return append(out, t.Lookup(textInboxDeployDown))
	case m.prop.err != nil:
		return append(out, t.Lookup(textInboxDeployFailed, m.serviceText(m.prop.err)))
	}
	seen := map[string]bool{}
	for _, n := range append(slices.Clone(m.snap.proposals.NotChecked), m.notChecked()...) {
		if !seen[n.Engine] {
			seen[n.Engine] = true
			out = append(out, t.Lookup(textInboxEngineDown, kittui.Escape(n.Engine), kittui.Escape(n.Reason)))
		}
	}
	return out
}

// inboxView draws the page: the open proposal, or the services that do not answer above the list of the others.
func (m *Model) inboxView(width, height int) string {
	m.scrollNote = ""
	if m.pv.open {
		return m.proposalDetailView(width, height)
	}
	var head []string
	for _, s := range m.silentServices() {
		head = append(head, m.wrapped(detailMargin, kittui.StyleFail, s, width)...)
	}
	if len(m.inbox.all) == 0 && m.inboxPending() {
		return strings.Join(append(head, m.line(detailMargin, kittui.StyleHint, m.text.Lookup(textPropLoading), width)), "\n")
	}
	if len(head) > 0 {
		head = append(head, "")
	}
	head = append(head, m.tickedHead(width)...)
	head = head[:min(len(head), max(height-minListRows, 0))]
	return strings.Join(append(head, m.listView(m.inbox.list, width, max(height-len(head), 1), len(head))), "\n")
}

// selectedInbox is the row under the cursor.
func (m *Model) selectedInbox() (inboxRow, bool) {
	id, ok := m.inbox.list.Selected()
	r, found := m.inbox.rows[id]
	return r, ok && found
}

// openInboxRow opens the proposal of a row the way the page of its area does.
func (m *Model) openInboxRow(id kittui.ItemID) tea.Cmd {
	r, ok := m.inbox.rows[id]
	switch {
	case !ok:
		return nil
	case r.ref.host:
		return m.readHostProposal(r.ref.id, false)
	}
	return m.showProposal(r.info)
}

// inboxDecisions are the keys that decide the marked row right in the list, which a proposal of the host takes as on
// Host > Proposals.
func (m *Model) inboxDecisions() []kittui.Hint {
	if m.tickedCount() > 0 {
		return m.batchHints()
	}
	r, ok := m.selectedInbox()
	if !ok || !r.ref.host || m.inbox.list.Searching() {
		return nil
	}
	return m.hostDecisionHints(r.info)
}

func (m *Model) inboxFilterHints() []kittui.Hint {
	if len(m.inbox.all) == 0 && m.inbox.area == "" && m.inbox.sender == "" || m.inbox.list.Searching() {
		return nil
	}
	return []kittui.Hint{{Action: actStackOnly, Label: textKeyPropFilter, Priority: 2}}
}

func (m *Model) inboxFooter(common, nav []kittui.Hint) []kittui.Hint {
	own := append(m.inboxFilterHints(), common...)
	own = append(own, m.tickHint())
	for _, h := range m.inboxDecisions() {
		h.Priority = 3
		own = append(own, h)
	}
	return m.listFooter(m.inbox.list, len(m.inbox.rows), textKeyDetails, own, nav)
}

// inboxAction gives a key to the open proposal or to the list of the page.
func (m *Model) inboxAction(id kittui.ActionID) (tea.Cmd, bool) {
	if m.pv.open {
		return m.proposalAction(id)
	}
	if id == actStackOnly {
		return m.openForm(m.inboxFilterForm()), true
	}
	if act := m.tickedAction(id); act != nil {
		return act(), true
	}
	r, ok := m.selectedInbox()
	if !ok || !r.ref.host || id != actApprove && id != actReject {
		return nil, false
	}
	if id == actReject {
		return m.askHostReject(r.info), true
	}
	return m.askHostApprove(r.info), true
}

func (m *Model) inboxFilterForm() *settingsForm {
	all := kittui.Choice{ID: filterAll, Label: textChoiceAll}
	areas := []kittui.Choice{all, choice(filterHost, textAreaHost)}
	if m.deployShown() || slices.ContainsFunc(m.inbox.all, func(r inboxRow) bool { return !r.ref.host }) {
		areas = append(areas, choice(filterDeploy, textAreaDeployment))
	}
	senders := []kittui.Choice{all}
	var names []string
	for _, r := range m.inbox.all {
		names = append(names, m.proposalSubmitter(r.info, false))
	}
	slices.Sort(names)
	for _, n := range slices.Compact(names) {
		senders = append(senders, kittui.Choice{ID: kittui.ChoiceID(senderPrefix + n), Text: kittui.Escape(n)})
	}
	area, sender := filterAll, filterAll
	if m.inbox.area != "" {
		area = m.inbox.area
	}
	if m.inbox.sender != "" && slices.Contains(names, m.inbox.sender) {
		sender = senderPrefix + m.inbox.sender
	}
	return m.newSettingsForm(formPropFilter, textTitlePropFilter, []kittui.FormField{
		choiceField("area", textFieldPropArea, textHintPropArea, areas, area),
		choiceField("sender", textFieldPropSender, textHintPropSender, senders, sender),
	})
}

func (m *Model) submitInboxFilter(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	area, sender := string(v["area"].Choice), string(v["sender"].Choice)
	if area == filterAll {
		area = ""
	}
	sender, _ = strings.CutPrefix(sender, senderPrefix)
	if sender == filterAll {
		sender = ""
	}
	m.inbox.area, m.inbox.sender = area, sender
	m.dropForm()
	m.fillInbox()
	return nil
}
