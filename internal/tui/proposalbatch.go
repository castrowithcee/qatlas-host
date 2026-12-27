package tui

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
)

// Ticked proposals are decided together: each is read, listed in one question and then decided one after another by
// the public command, with one password prompt of sudo at most. Each is read again right before its command, and
// that read decides what runs: a free command and a proposal that needs an input never get an approval here. The
// first failure ends the sequence and leaves the rest open.

// formBatchReject asks for the reason of rejecting the ticked proposals.
const formBatchReject formKind = 995

type batchVerdict int

const (
	batchReady batchVerdict = iota
	batchExcluded
	batchSkipped
	batchDone
	batchFailed
)

type batchItem struct {
	inboxRow
	// fingerprint is the one at the time of the tick.
	fingerprint string
	verdict     batchVerdict
	// why is the reason of a proposal left out or failed.
	why string
	// lines describe the change in the question, args are the arguments after qhost that decide the proposal.
	lines []kittui.DialogLine
	args  []string
	// deadline is how long the change waits for a confirmation, empty for one without.
	deadline string
}

type propBatch struct {
	gen    int
	page   string
	reject bool
	reason string
	items  []*batchItem
	next   int
	// waiting is the note of a change that has to be confirmed, host says a change of the host was approved.
	waiting string
	host    bool
}

type batchRead struct {
	res control.ProposalShowResult
	err error
}

// batchPlanMsg carries the read of every ticked proposal, batchStepMsg that of the next one to decide.
type batchPlanMsg struct {
	gen   int
	reads []batchRead
}

type batchStepMsg struct {
	gen  int
	read batchRead
}

func (msg batchPlanMsg) step(m *Model) tea.Cmd {
	m.applyBatchPlan(msg)
	return nil
}

func (msg batchStepMsg) step(m *Model) tea.Cmd { return m.applyBatchStep(msg) }

// batchStart takes the key that decides the ticked proposals: rejecting asks for the reason first.
func (m *Model) batchStart(id kittui.ActionID) tea.Cmd {
	if m.batch != nil || m.settingsBusy() {
		m.info(m.text.Lookup(textActionBusy))
		return nil
	}
	m.decision = nil
	if id == actReject {
		f := m.newSettingsForm(formBatchReject, textTitleBatchReject, []kittui.FormField{
			textField("reason", textFieldPropReason, textHintPropReason, ""),
		})
		if f == nil {
			return nil
		}
		return m.openForm(f)
	}
	return m.batchPlan(false, "")
}

// submitBatchReason checks the reason and goes on to the question of rejecting.
func (m *Model) submitBatchReason(f *settingsForm, reason string) tea.Cmd {
	if utf8.RuneCountInString(reason) > maxRejectReason || strings.IndexFunc(reason, unicode.IsControl) >= 0 || !utf8.ValidString(reason) {
		f.problems(m.bad("reason", textProblemPropReason))
		return nil
	}
	m.dropForm()
	return m.batchPlan(true, reason)
}

// tickedItems are the ticked proposals of a page in the order of its list.
func (m *Model) tickedItems(page string) []*batchItem {
	_, _, all := m.tickList(page)
	var out []*batchItem
	for _, r := range all {
		if fp, ok := m.ticks[page][r.ref]; ok {
			out = append(out, &batchItem{inboxRow: r, fingerprint: fp})
		}
	}
	return out
}

// batchReader returns the read of one proposal at the service it came from.
func (m *Model) batchReader(ref propRef) func() batchRead {
	if ref.host {
		h, ctx := m.hostProps, m.ctx
		return func() batchRead {
			if h == nil {
				return batchRead{err: errNoHostProposals}
			}
			res, err := h.ProposalShow(ctx, ref.id)
			return batchRead{res: res, err: err}
		}
	}
	ctx, b := m.engineCtx(m.flowEngine(ref.engine)), m.backend
	return func() batchRead {
		res, err := b.ProposalShow(ctx, ref.id)
		return batchRead{res: res, err: err}
	}
}

func (m *Model) batchPlan(reject bool, reason string) tea.Cmd {
	page := m.tickPage()
	items := m.tickedItems(page)
	if len(items) == 0 {
		return nil
	}
	m.batchGen++
	m.batch = &propBatch{gen: m.batchGen, page: page, reject: reject, reason: reason, items: items}
	reads := make([]func() batchRead, len(items))
	for i, it := range items {
		reads[i] = m.batchReader(it.ref)
	}
	gen := m.batchGen
	return func() tea.Msg {
		out := make([]batchRead, len(reads))
		for i, read := range reads {
			out[i] = read()
		}
		return batchPlanMsg{gen: gen, reads: out}
	}
}

// batchCheck says what becomes of the proposal as it reads now: it gets the arguments of its command only when it is
// still the ticked one and, for an approval, is no free command and needs no input.
func (m *Model) batchCheck(b *propBatch, it *batchItem, r batchRead) {
	t := m.text
	it.verdict, it.why, it.args, it.lines, it.deadline = batchSkipped, "", nil, nil, ""
	switch {
	case r.err != nil:
		it.why = t.Lookup(textBatchUnread, m.serviceText(r.err))
		return
	case r.res.State != control.ProposalOpen:
		it.why = t.Lookup(textBatchNotOpen)
		return
	case !b.reject && r.res.Fingerprint != it.fingerprint:
		it.why = t.Lookup(textBatchChanged)
		return
	}
	var args []string
	if b.reject {
		args = []string{"proposal", "reject", it.ref.id}
		if b.reason != "" {
			args = append(args, "--reason", b.reason)
		}
		args = append(args, "--output", "json")
	} else if args = m.batchApproval(it, r.res); args == nil {
		it.verdict = batchExcluded
		return
	}
	if !it.ref.host && !(r.res.Kind == control.ProposalKindWindow && !b.reject && hostWindowEngine(m.flowEngine(it.ref.engine))) {
		args = m.engineArgs(m.flowEngine(it.ref.engine), args)
	}
	it.verdict, it.args = batchReady, args
}

// batchApproval are the arguments that approve the proposal together with others; nil leaves it out, with why.
func (m *Model) batchApproval(it *batchItem, res control.ProposalShowResult) []string {
	t := m.text
	bound := []string{it.ref.id, "--fingerprint", it.fingerprint, "--confirm", "--output", "json"}
	switch {
	case res.Kind == control.ProposalKindCommand:
		it.why = t.Lookup(textBatchFree)
	case aloneKinds[res.Kind].batch != "":
		it.why = t.Lookup(aloneKinds[res.Kind].batch)
	case res.Kind == control.ProposalKindHostChange:
		d := m.hostProposalDetail(res)
		switch {
		case !d.approvable():
			it.why = t.Lookup(textBatchUnknown)
		case hostproposal.NeedsPassword(d.change.Action):
			it.why = t.Lookup(textBatchInput)
		default:
			it.lines = append(it.lines, kittui.DialogLine{Text: d.plan.Sentence})
			if risk := m.hostProposalRisk(d.change.Action, d.change.Args); risk != "" {
				it.lines = append(it.lines, kittui.DialogLine{Text: risk, Style: kittui.StyleFail})
			}
			if d.plan.RevertAfter > 0 {
				it.deadline = strings.TrimSuffix(d.plan.RevertAfter.String(), "0s")
			}
			return append([]string{"host", "apply", "--proposal"}, bound...)
		}
	case batchNeedsInput(res):
		it.why = t.Lookup(textBatchInput)
	case isKindProposal(res.Kind):
		return append([]string{"proposal", "approve"}, bound...)
	default:
		it.why = t.Lookup(textBatchUnknown)
	}
	return nil
}

// batchNeedsInput says approving the proposal asks the person something: a folder to add its host key and files, a
// rollback what happens to the data, a handover what to compare, a channel its secret parts.
func batchNeedsInput(res control.ProposalShowResult) bool {
	switch {
	case res.Kind == control.ProposalKindSourceAdd, res.Kind == control.ProposalKindRollback, isHandoverKind(res.Kind):
		return true
	case !isChannelKind(res.Kind):
		return false
	}
	var c control.ProposalNotifyChannel
	if json.Unmarshal(res.Content, &c) != nil {
		return true
	}
	switch c.Type {
	case control.NotifyWebhook, control.NotifySlack, control.NotifyTelegram:
		return true
	case control.NotifySMTP:
		return c.User != ""
	}
	return false
}

// applyBatchPlan shows the question with one entry per proposal.
func (m *Model) applyBatchPlan(msg batchPlanMsg) {
	b := m.batch
	if b == nil || msg.gen != b.gen {
		return
	}
	if m.tickPage() != b.page || m.modal != nil || m.set.form != nil {
		m.batch = nil
		return
	}
	orderBatch(b.items, msg.reads)
	ready := 0
	for i, it := range b.items {
		m.batchCheck(b, it, msg.reads[i])
		if it.verdict == batchReady {
			ready++
		}
	}
	title, question, consequence := batchTexts(b.reject, ready)
	what := m.text.Lookup(consequence)
	var yes func() tea.Cmd
	answers := []kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}}
	if ready > 0 {
		yes = func() tea.Cmd { return m.runBatch(b) }
	} else {
		what = m.text.Lookup(textBatchNone)
	}
	q := m.text.Lookup(question, ready)
	m.askSheet(title, q, what, func(width int) []string { return m.batchLines(b, width) }, answers, yes)
	if m.modal == nil || m.modal.question != q {
		m.batch = nil
		return
	}
	if yes == nil {
		m.batch = nil
		return
	}
	m.modal.drop = func() { m.batch = nil }
}

// batchTexts are the title, the question and the consequence of deciding ready proposals.
func batchTexts(reject bool, ready int) (title, question, consequence kittui.TextID) {
	title, question, consequence = textTitleBatchApprove, textAskBatchApprove, textWhatBatchApprove
	if ready == 1 {
		question = textAskBatchOne
	}
	if reject {
		title, question, consequence = textTitleBatchReject, textAskBatchReject, textWhatBatchReject
		if ready == 1 {
			question = textAskBatchRejectOne
		}
	}
	return title, question, consequence
}

// batchName names a proposal in the question and in the result.
func (m *Model) batchName(it *batchItem) string {
	kind := m.proposalKindWord(it.info.Kind)
	if it.ref.host && it.info.Kind == control.ProposalKindHostChange {
		kind = m.text.Lookup(textPropKindHostChange)
	}
	return m.inboxAreaWord(it.ref) + " · " + kittui.Escape(kind) + " · " + kittui.Escape(proposalShort(it.ref.id))
}

// batchLines are the entries of the question. Text a submitter wrote is escaped and marked as their reason.
func (m *Model) batchLines(b *propBatch, width int) []string {
	t := m.text
	var lines []string
	add := func(indent int, style kittui.TextStyle, text string) {
		lines = append(lines, m.wrapped(indent, style, text, width)...)
	}
	for _, it := range b.items {
		switch it.verdict {
		case batchReady:
			add(detailMargin, kittui.StyleText, m.batchName(it))
			add(detailIndent, kittui.StyleHint, t.Lookup(textBatchFrom, m.proposalSubmitter(it.info, false)))
			if it.info.Reason != "" {
				add(detailIndent, kittui.StyleHint, t.Lookup(textBatchReason, kittui.Escape(proposalShort(it.info.Reason))))
			}
			for _, l := range it.lines {
				add(detailIndent, l.Style, kittui.Escape(l.Text))
			}
		default:
			add(detailMargin, kittui.StyleWarn, t.Lookup(textBatchLeftOut, m.batchName(it), it.why))
		}
	}
	return lines
}

// runBatch asks sudo for the password once and then decides one proposal after another.
func (m *Model) runBatch(b *propBatch) tea.Cmd {
	m.beginSetting()
	return m.runHost(HostRequest{Validate: true}, func(out []byte, err error) tea.Cmd {
		if m.batch != b {
			return nil
		}
		if err != nil {
			return m.endBatch(b, m.sudoProblem(out, err))
		}
		return m.batchStep(b)
	})
}

// batchStep reads the next ready proposal again, or ends the sequence.
func (m *Model) batchStep(b *propBatch) tea.Cmd {
	for ; b.next < len(b.items); b.next++ {
		if it := b.items[b.next]; it.verdict == batchReady {
			read, gen := m.batchReader(it.ref), b.gen
			m.beginSetting()
			return func() tea.Msg { return batchStepMsg{gen: gen, read: read()} }
		}
	}
	return m.endBatch(b, "")
}

// applyBatchStep runs the command of the proposal when the read just made still lets it through.
func (m *Model) applyBatchStep(msg batchStepMsg) tea.Cmd {
	b := m.batch
	if b == nil || msg.gen != b.gen || b.next >= len(b.items) {
		return nil
	}
	it := b.items[b.next]
	if msg.read.err != nil {
		it.verdict, it.why = batchFailed, m.text.Lookup(textBatchUnread, m.serviceText(msg.read.err))
		return m.endBatch(b, "")
	}
	m.batchCheck(b, it, msg.read)
	if it.verdict != batchReady {
		b.next++
		return m.batchStep(b)
	}
	// The command runs without a prompt on an empty standard input, with the password given once at the start.
	cmd, err := m.root.build(HostRequest{Args: it.args, EmptyInput: true})
	if err == nil && cmd == nil {
		err = errNoRunner
	}
	if err != nil {
		it.verdict, it.why = batchFailed, m.sudoProblem(nil, err)
		return m.endBatch(b, "")
	}
	return m.runHostBackground(cmd, nil, func(out []byte, err error) tea.Cmd { return m.batchRan(b, it, out, err) })
}

func (m *Model) batchRan(b *propBatch, it *batchItem, out []byte, err error) tea.Cmd {
	if m.batch != b {
		return nil
	}
	report, ok := parseReport(out)
	hostChange := !b.reject && it.info.Kind == control.ProposalKindHostChange
	switch {
	case hostChange && ok && report.Result != hostchange.ResultApplied && report.Result != hostchange.ResultUnchanged:
		it.verdict, it.why = batchFailed, report.Error
	case err != nil, hostChange && !ok:
		it.verdict, it.why = batchFailed, m.sudoProblem(out, err)
	default:
		it.verdict = batchDone
		delete(m.ticks[b.page], it.ref)
	}
	b.host = b.host || it.ref.host
	b.next++
	if it.verdict != batchDone {
		return m.endBatch(b, "")
	}
	if it.deadline != "" && !b.reject {
		// A change that waits for a confirmation is not followed by another one, which could depend on it or hide it.
		b.waiting = m.text.Lookup(textHostDoneBack, report.JournalID, it.deadline)
		return m.endBatch(b, "")
	}
	return m.batchStep(b)
}

// endBatch shows what became of every proposal and reads the lists again; no proposal opens by itself.
func (m *Model) endBatch(b *propBatch, problem string) tea.Cmd {
	m.batch, m.decision = nil, nil
	m.set.finish()
	m.showBatchResult(b, problem)
	cmds := []tea.Cmd{m.reloadNow(), m.rereadHostProposals()}
	if b.host {
		cmds = append(cmds, m.loadSystem(true), m.afterHostChange())
	}
	return tea.Batch(cmds...)
}

func (m *Model) showBatchResult(b *propBatch, problem string) {
	t := m.text
	done := textBatchApproved
	if b.reject {
		done = textBatchRejected
	}
	count := map[kittui.TextID]int{}
	type entry struct {
		group kittui.TextID
		text  string
		style kittui.TextStyle
	}
	var entries []entry
	for _, it := range b.items {
		e := entry{group: textBatchNotTried, text: m.batchName(it), style: kittui.StyleText}
		switch it.verdict {
		case batchDone:
			e.group = done
		case batchFailed:
			e.group, e.style = textBatchFailed, kittui.StyleFail
		case batchSkipped:
			e.group, e.style = textBatchSkipped, kittui.StyleWarn
		case batchExcluded:
			e.group, e.style = textBatchExcluded, kittui.StyleWarn
		}
		if it.why != "" {
			e.text = t.Lookup(textBatchLeftOut, e.text, kittui.Escape(it.why))
		}
		count[e.group]++
		entries = append(entries, e)
	}
	groups := []kittui.TextID{done, textBatchFailed, textBatchSkipped, textBatchExcluded, textBatchNotTried}
	body := func(width int) []string {
		var lines []string
		for _, note := range []string{problem, b.waiting} {
			if note != "" {
				lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, kittui.Escape(note), width)...)
			}
		}
		for _, g := range groups {
			for _, e := range entries {
				if e.group == g {
					lines = append(lines, m.wrapped(detailMargin, e.style, t.Lookup(g, e.text), width)...)
				}
			}
		}
		return lines
	}
	sum := t.Lookup(textBatchSum, count[done], count[textBatchFailed],
		count[textBatchSkipped]+count[textBatchExcluded], count[textBatchNotTried])
	m.askSheet(textTitleBatchResult, t.Lookup(textBatchFinished), sum, body,
		[]kittui.Answer{{Action: actNo, Label: textAnswerClose}}, nil)
}
