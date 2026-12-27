package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The handovers under way on this host stand in the list of the proposals, after the proposals, and only while there are
// some. Opening one shows all the service knows of it. A handover that ended is no longer listed.

const hovPrefix = "handover:"

// formHandoverResolve asks how an import ended that nobody reported.
const formHandoverResolve formKind = 993

// handoverEnded says the state is one in which the handover has ended and waits for nobody.
func handoverEnded(state string) bool {
	return slices.Contains([]string{control.HandoverImported, control.HandoverRemoved, control.HandoverKept, control.HandoverRejected,
		control.HandoverFailed, control.HandoverExpired, control.HandoverEnded}, state)
}

// handoverItems are the rows of the handovers under way; it also keeps them by row for opening one.
func (m *Model) handoverItems() []kittui.ListItem {
	m.prop.hov = map[kittui.ItemID]control.HandoverInfo{}
	t := m.text
	var items []kittui.ListItem
	for _, h := range m.snap.handovers.Handovers {
		if handoverEnded(h.State) {
			continue
		}
		id := kittui.ItemID(hovPrefix + h.Engine + ":" + h.ID)
		tone := kittui.StyleText
		if h.State == control.HandoverNeedsAdmin {
			tone = kittui.StyleWarn
		}
		m.propTones[h.State] = tone
		items = append(items, kittui.ListItem{ID: id, Cells: []string{m.handoverKindWord(h.Side), kittui.Escape(proposalShort(h.Station)),
			t.Lookup(textHovCell, kittui.Escape(proposalShort(h.Stack)), kittui.Escape(proposalShort(h.Peer))),
			m.proposalTime(h.Created), m.proposalTime(h.Expires), h.State}})
		m.prop.hov[id] = h
	}
	return items
}

func (m *Model) handoverKindWord(side string) string {
	if side == control.HandoverSource {
		return m.text.Lookup(textHovKindOut)
	}
	return m.text.Lookup(textHovKindIn)
}

// openHandover shows the handover of a row; nothing is read, since the list holds all of it.
func (m *Model) openHandover(id kittui.ItemID, h control.HandoverInfo) tea.Cmd {
	m.pv = proposalView{open: true, loaded: true, id: h.ID, hov: id, home: m.area, engine: m.flowEngine(h.Engine), gen: m.pv.gen + 1, foldAt: -1}
	return nil
}

// proposalOrHandoverLines are the lines of the view that is open.
func (m *Model) proposalOrHandoverLines(width int) []string {
	if m.pv.hov != "" {
		return m.handoverLines(width)
	}
	return m.proposalLines(width)
}

// handoverLines are what the service knows of the handover, then what an administrator does about it.
func (m *Model) handoverLines(width int) []string {
	t := m.text
	h, ok := m.prop.hov[m.pv.hov]
	title := m.handoverKindWord(h.Side)
	lines := []string{"  " + m.styles.TitleLine(title, kittui.Escape(proposalShort(h.ID)), max(width-2, 1)), ""}
	if !ok {
		return append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textHovGone), width)...)
	}
	tone := kittui.StyleText
	if h.State == control.HandoverNeedsAdmin {
		tone = kittui.StyleWarn
	}
	fields := []field{
		{t.Lookup(textHovFieldStack), proposalShort(h.Stack), kittui.StyleText},
		{t.Lookup(textHovFieldPeer), proposalShort(h.Peer), kittui.StyleText},
		{t.Lookup(textHovFieldStation), proposalShort(h.Station), kittui.StyleText},
		{t.Lookup(textPropFieldState), h.State, tone},
	}
	if h.Fingerprint != "" {
		fields = append(fields, field{t.Lookup(textHovFieldKey), h.Fingerprint, kittui.StyleWarn})
	}
	if h.SHA256 != "" {
		fields = append(fields, field{t.Lookup(textHovFieldSum), h.SHA256, kittui.StyleWarn})
	}
	if h.Size > 0 {
		fields = append(fields, field{t.Lookup(textHovFieldSize), t.Lookup(textHovSize, humanSize(h.Received), humanSize(h.Size)), kittui.StyleText})
	}
	fields = append(fields, field{t.Lookup(textHovFieldCreated), m.proposalTime(h.Created), kittui.StyleText},
		field{t.Lookup(textPropFieldExpires), m.proposalTime(h.Expires), kittui.StyleText})
	if h.Proposal != "" {
		fields = append(fields, field{t.Lookup(textHovFieldProposal), h.Proposal, kittui.StyleText})
	}
	if h.Engine != "" && m.multiEngine() {
		fields = append(fields, field{t.Lookup(textPropFieldEngine), h.Engine, kittui.StyleText})
	}
	lines = append(lines, m.wholeValueLines(fields, width)...)
	if h.Fingerprint != "" || h.SHA256 != "" {
		lines = append(lines, "")
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textHovCompare), width)...)
	}
	if h.Note != "" {
		lines = append(lines, "")
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textHovNote, proposalShort(h.Note)), width)...)
	}
	if h.State == control.HandoverNeedsAdmin {
		lines = append(lines, "", m.line(detailMargin, kittui.StyleWarn, t.Lookup(textHovNeedsAdmin), width))
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, m.needsAdminWay(h), width)...)
	}
	return lines
}

// needsAdminWay says what an administrator does about a handover that waits for one.
func (m *Model) needsAdminWay(h control.HandoverInfo) string {
	if h.Side == control.HandoverSource {
		return m.text.Lookup(textHovWaySource, kittui.Escape(proposalShort(h.Peer)), h.Stack, h.Stack)
	}
	return m.text.Lookup(textHovWayTarget, h.Stack)
}

// handoverResolvable says the open handover is one that the key can end: an import on this host that waits for an
// administrator.
func (m *Model) handoverResolvable() bool {
	h, ok := m.prop.hov[m.pv.hov]
	return ok && h.Side == control.HandoverTarget && h.State == control.HandoverNeedsAdmin
}

// handoverHints is the key that ends a handover, offered only where it can.
func (m *Model) handoverHints() []kittui.Hint {
	if m.pv.hov != "" && m.handoverResolvable() {
		return []kittui.Hint{{Action: actApprove, Label: textKeyHovResolve, Priority: 3}}
	}
	return nil
}

// Outcomes of `stack handover resolve`.
const (
	outcomeImported = "imported"
	outcomeFailed   = "failed"
)

// askHandoverResolve asks how the import ended; on the other host's side it only names the way.
func (m *Model) askHandoverResolve() tea.Cmd {
	h, ok := m.prop.hov[m.pv.hov]
	switch {
	case !ok:
		m.info(m.text.Lookup(textHovGone))
	case !m.handoverResolvable():
		m.info(m.needsAdminWayOrNone(h))
	default:
		f := &handoverFlow{id: h.ID, stack: h.Stack, peer: h.Peer, engine: h.Engine}
		form := m.newSettingsForm(formHandoverResolve, textTitleHovResolve, []kittui.FormField{
			choiceField("outcome", textFieldHovOutcome, textHintHovOutcome,
				[]kittui.Choice{choice(outcomeImported, textHovOutcomeImported), choice(outcomeFailed, textHovOutcomeFailed)}, outcomeImported)})
		if form != nil {
			form.hov = f
			form.form.SetLead(textLeadHovResolve)
		}
		return m.openForm(form)
	}
	return nil
}

func (m *Model) needsAdminWayOrNone(h control.HandoverInfo) string {
	if h.State == control.HandoverNeedsAdmin {
		return m.needsAdminWay(h)
	}
	return m.text.Lookup(textHovNoResolve)
}

// submitHandoverForm submits the forms of a handover.
func (m *Model) submitHandoverForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formHandoverImport:
		return m.submitHandoverImport(f, v)
	case formHandoverRemove:
		return m.submitHandoverRemove(f, v)
	}
	return m.submitHandoverResolve(f, v)
}

// handoverResolved is the answer of `stack handover resolve`.
type handoverResolved struct{ Handover, Stack, State string }

func (r handoverResolved) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneHovResolve, kittui.Escape(proposalShort(r.Stack))))
	m.pv = proposalView{gen: m.pv.gen}
	return m.reloadNow()
}

// submitHandoverResolve asks for the command that reports how the import ended.
func (m *Model) submitHandoverResolve(form *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	f, t := form.hov, m.text
	outcome := string(v["outcome"].Choice)
	says := textHovSaysImported
	if outcome == outcomeFailed {
		says = textHovSaysFailed
	}
	args := []string{"stack", "handover", "resolve", f.id, "--outcome", outcome, "--confirm", "--output", "json"}
	m.askSettingSudo(settingChange{title: textTitleHovResolve, question: t.Lookup(textAskHovResolve, kittui.Escape(proposalShort(f.stack))),
		consequence: t.Lookup(says, kittui.Escape(proposalShort(f.peer))), op: opProposalApply, name: f.id, args: m.engineArgs(f.engine, args),
		decode: decodeSudo[handoverResolved](func(r handoverResolved) bool { return r.Handover != "" })})
	return nil
}

// handoverContentLines is what a proposal of a handover holds: the stack, the other host and the value to compare. The
// effect comes with the approval, since only a run with root works it out.
func (m *Model) handoverContentLines(width int) []string {
	t := m.text
	f, ok := m.handoverContent()
	if !ok {
		return m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropContentBad), width)
	}
	fields := []field{{t.Lookup(textHovFieldStack), proposalShort(f.stack), kittui.StyleText}, {t.Lookup(textHovFieldPeer), proposalShort(f.peer), kittui.StyleText}}
	switch f.kind {
	case control.ProposalKindStackHandoverExport:
		fields = append(fields, field{t.Lookup(textHovFieldKey), f.compare, kittui.StyleWarn})
	case control.ProposalKindStackHandoverImport:
		fields = append(fields, field{t.Lookup(textHovFieldSum), f.compare, kittui.StyleWarn})
	}
	lines := m.wholeValueLines(fields, width)
	if f.compare != "" {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textHovCompare), width)...)
	}
	lines = append(lines, "", m.line(detailMargin, kittui.StyleActive, t.Lookup(textPropHeadEffect), width))
	return append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textHovEffectLater), width)...)
}

// handoverStopLines names the handover that keeps a stack stopped, if one does.
func (m *Model) handoverStopLines(r stackRow, width int) []string {
	for _, h := range m.snap.handovers.Handovers {
		if h.Side == control.HandoverSource && h.Stack == r.name && inEngine(h.Engine, r.engine) && !handoverEnded(h.State) && h.State != control.HandoverExportProposed {
			return m.wrapped(detailIndent, kittui.StyleWarn, m.text.Lookup(textHovStopped, proposalShort(h.Peer), h.State), width)
		}
	}
	return nil
}

// proposalState is the state of the open view of the Proposals area: a handover, else a proposal.
func (m *Model) proposalState() string {
	if m.pv.hov != "" {
		return "handover"
	}
	return "preview"
}

// wholeValueLines are fieldLines in which a value that a person compares is never cut: one that does not fit its line
// stands whole below it.
func (m *Model) wholeValueLines(fields []field, width int) []string {
	var lines []string
	for i, line := range m.fieldLines(fields, width) {
		lines = append(lines, line)
		if f := fields[i]; f.tone == kittui.StyleWarn && !strings.Contains(ansi.Strip(line), f.value) {
			lines = append(lines, m.wrapped(detailIndent, f.tone, f.value, width)...)
		}
	}
	return lines
}
