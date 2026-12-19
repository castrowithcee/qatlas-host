package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// The section Proposals of the view of a coupled host lists what this station proposed there. The host answers the
// list each time, nothing is kept here. The list is read when the view opens and on reload, never twice at once.

// StationProposer asks a coupled host about the proposals of this station through the host service. A HostsReader
// may implement it; the view of a host offers proposals only then.
type StationProposer interface {
	ControlProposals(ctx context.Context, host string) (control.ControlProposalsResult, error)
	ControlPropose(ctx context.Context, args control.ControlProposeArgs) (control.StationProposal, error)
	ControlWithdraw(ctx context.Context, args control.ControlWithdrawArgs) (control.StationProposal, error)
}

func (h *HostChannel) ControlProposals(ctx context.Context, host string) (res control.ControlProposalsResult, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlProposalsCommand, control.ControlProposalsArgs{Host: host}, &res)
	return res, err
}

func (h *HostChannel) ControlPropose(ctx context.Context, args control.ControlProposeArgs) (res control.StationProposal, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlProposeCommand, args, &res)
	return res, err
}

func (h *HostChannel) ControlWithdraw(ctx context.Context, args control.ControlWithdrawArgs) (res control.StationProposal, err error) {
	err = client.Do(ctx, h.endpoint, control.CoupledTimeout, control.ControlWithdrawCommand, args, &res)
	return res, err
}

// ctlProps is what the open host view holds of its proposals. gen changes whenever a view opens or closes, so an
// answer that comes late is dropped.
type ctlProps struct {
	gen     int
	host    string
	read    bool
	reading bool
	sending bool
	err     error
	list    []control.CoupledProposal
	// more says older proposals are left out; stacksGone, stacksMore and stacksPart say the same of the proposals for
	// stacks: the host gave none, left older ones out, or a deploy service did not answer.
	more, stacksGone, stacksMore, stacksPart bool
}

// ctlPropListMsg carries a read of the list; ctlSentMsg the result of a proposal or a withdrawal and, after a
// result that may have changed the host, the list read right after it.
type ctlPropListMsg struct {
	gen  int
	host string
	res  control.ControlProposalsResult
	err  error
}

type ctlSentMsg struct {
	ctlPropListMsg
	withdrawn bool
	err       error
	listed    bool
}

func (m *Model) proposer() StationProposer {
	p, _ := m.hosts.(StationProposer)
	return p
}

// canPropose says the pairing gives this station the role that may propose.
func canPropose(h control.HostEntry) bool { return h.Role == pairtoken.RolePropose }

// openHostEntry is the host whose view is open.
func (m *Model) openHostEntry() (control.HostEntry, bool) {
	h, ok := m.ctl.byID[m.ctl.openID]
	return h, ok && m.ctl.open
}

// startProposals begins the state of a view that was just opened and reads the list of a host that may propose.
func (m *Model) startProposals() tea.Cmd {
	c := &m.ctl
	c.props = ctlProps{gen: c.props.gen + 1}
	if h, ok := m.openHostEntry(); ok && canPropose(h) {
		c.props.host = h.Name
		return m.readProposals()
	}
	return nil
}

// readProposals reads the list off the event loop; one under way is not started twice.
func (m *Model) readProposals() tea.Cmd {
	p, pr := m.proposer(), &m.ctl.props
	if pr.reading || pr.host == "" {
		return nil
	}
	if p == nil {
		pr.read, pr.err = true, errNoHostsReader
		return nil
	}
	pr.reading = true
	gen, host, ctx := pr.gen, pr.host, m.ctx
	return func() tea.Msg {
		res, err := p.ControlProposals(ctx, host)
		return ctlPropListMsg{gen: gen, host: host, res: res, err: err}
	}
}

// current says an answer belongs to the host view that is open now.
func (msg ctlPropListMsg) current(m *Model) bool {
	h, ok := m.openHostEntry()
	return ok && msg.gen == m.ctl.props.gen && msg.host == h.Name
}

func (msg ctlPropListMsg) applyTo(m *Model) {
	if !msg.current(m) {
		return
	}
	m.ctl.props.reading = false
	m.takeList(msg)
}

func (m *Model) takeList(msg ctlPropListMsg) {
	pr := &m.ctl.props
	pr.read, pr.err = true, msg.err
	if msg.err == nil {
		pr.list, pr.more = msg.res.Merged(), msg.res.More
		pr.stacksGone, pr.stacksMore, pr.stacksPart = msg.res.StacksUnavailable, msg.res.StackMore, msg.res.StackUnanswered
	}
}

func (msg ctlSentMsg) applyTo(m *Model) {
	t, host := m.text, kittui.Escape(msg.host)
	title, note := textCtlSentTitle, textCtlSentNote
	if msg.withdrawn {
		title, note = textCtlWithdrawnTitle, textCtlWithdrawnNote
	}
	if !msg.current(m) {
		// The view is gone, so the result shows in the status line and never over what is open now.
		if msg.err == nil {
			m.notice = t.Lookup(title, host)
			return
		}
		why, _ := m.ctlFailure(msg.err)
		m.warn(t.Lookup(textCtlFailTitle, host) + " " + why)
		return
	}
	m.ctl.props.sending = false
	if msg.listed {
		m.ctl.props.reading = false
		m.takeList(msg.ctlPropListMsg)
	}
	if msg.err != nil {
		why, next := m.ctlFailure(msg.err)
		m.hostNotice(t.Lookup(textCtlFailTitle, host), []kittui.DialogLine{{Text: why, Style: kittui.StyleWarn}, {Text: next, Style: kittui.StyleHint}})
		return
	}
	m.hostNotice(t.Lookup(title, host), dialogLines([]string{t.Lookup(note)}))
}

// ctlReason is the explanation and the next step of a code of the commands about the proposals on a coupled host.
// msg says the explanation holds the message of the host.
type ctlReason struct {
	why, next kittui.TextID
	msg       bool
}

var ctlReasons = map[string]ctlReason{
	control.CodeControlAreaOff:     {why: textCtlWhyAreaOff, next: textCtlNextAreaOn},
	control.CodeNotCoupled:         {why: textCtlWhyNotCoupled, next: textCtlNextHosts},
	control.CodeCoupledReadOnly:    {why: textCtlWhyReadOnly, next: textCtlNextRole},
	control.CodeCoupledUnreachable: {why: textCtlWhyUnreachable, next: textCtlNextCheckHost},
	control.CodeCoupledRejected:    {why: textCtlWhyRejected, next: textCtlNextCouple},
	control.CodeCoupledTimeout:     {why: textCtlWhyTimedOut, next: textCtlNextAgain},
	control.CodeCoupledInvalid:     {why: textCtlWhyBadAnswer, next: textCtlNextVersion},
	control.CodeCoupledUnsupported: {why: textCtlWhyUnsupported, next: textCtlNextUpdate},
	control.CodeCoupledRefused:     {why: textCtlWhyRefused, next: textCtlNextRefused, msg: true},
	control.CodeCoupledUnclear:     {why: textCtlWhyUnclear, next: textCtlNextList},
	control.CodeHostKeyMismatch:    {why: textCtlWhyKeyChanged, next: textCtlNextKey},
	control.CodeInvalid:            {why: textCtlWhyInvalidArgs, next: textCtlNextFix, msg: true},
}

// ctlFailure is the explanation and the next step of a failed call. A text of the host is escaped.
func (m *Model) ctlFailure(err error) (why, next string) {
	t := m.text
	var remote *control.Error
	if !errors.As(err, &remote) || remote.Code == control.CodeNotAdmin || remote.Code == control.CodeNoAccess {
		return m.controlError(err), t.Lookup(textCtlPropNextReload)
	}
	r, ok := ctlReasons[remote.Code]
	switch {
	case !ok:
		return t.Lookup(textCtlPropOther, kittui.Escape(remote.Message)), t.Lookup(textCtlPropNextReload)
	case r.msg:
		return t.Lookup(r.why, kittui.Escape(remote.Message)), t.Lookup(r.next)
	}
	return t.Lookup(r.why), t.Lookup(r.next)
}

// ctlKind is the change of a proposal in words.
func (m *Model) ctlKind(p control.CoupledProposal) string {
	t, arg := m.text, ""
	if len(p.Args) > 0 {
		arg = kittui.Escape(p.Args[0])
	}
	if id, ok := stackKinds[p.Action]; ok {
		return t.Lookup(id, stackLabel(p.Stack, p.Engine))
	}
	switch {
	case p.Action == "packages.upgrade":
		return t.Lookup(textCtlKindUpdates)
	case p.Action == "recipe.install" && arg != "":
		return t.Lookup(textCtlKindRecipe, arg)
	case p.Action == "service.restart" && arg != "":
		return t.Lookup(textCtlKindService, arg)
	}
	return t.Lookup(textCtlKindOther, kittui.Escape(p.Action+" "+strings.Join(p.Args, " ")))
}

// stackKinds are the changes of a proposal for a stack, by the action Merged gives it.
var stackKinds = map[string]kittui.TextID{"stack." + control.StackActionRestart: textCtlKindRestart,
	"stack." + control.StackActionUpdate: textCtlKindUpdate, "stack." + control.StackActionDeploy: textCtlKindDeploy}

// ctlState is the state of a proposal in words and its tone.
func (m *Model) ctlState(state string) (string, kittui.TextStyle) {
	id, tone := textCtlStateUnknown, kittui.StyleHint
	switch state {
	case control.ProposalOpen:
		id, tone = textCtlStateOpen, kittui.StyleWarn
	case control.ProposalWithdrawn:
		id = textCtlStateWithdrawn
	case control.ProposalRejected:
		id, tone = textCtlStateRejected, kittui.StyleFail
	case control.ProposalApproving:
		id, tone = textCtlStateApproving, kittui.StyleWarn
	case control.ProposalApplied:
		id, tone = textCtlStateApplied, kittui.StyleOK
	case control.ProposalFailed:
		id, tone = textCtlStateFailed, kittui.StyleFail
	case control.ProposalExpired:
		id = textCtlStateExpired
	}
	return m.text.Lookup(id), tone
}

// controlProposalLines is the section Proposals: the list of a host that may propose, one sentence for a host that
// may not.
func (m *Model) controlProposalLines(h control.HostEntry, w int) []string {
	t, pr := m.text, &m.ctl.props
	if !canPropose(h) {
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textCtlPropRead), w)
	}
	out := m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlPropNote), w)
	if pr.err != nil {
		why, next := m.ctlFailure(pr.err)
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleFail, why, w)...)
		out = append(out, m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textCtlNextStep, next), w)...)
	}
	switch {
	case !pr.read:
		return append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlPropReading), w)...)
	case len(pr.list) == 0 && pr.err == nil:
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textCtlPropNone), w)...)
		return append(out, m.ctlProposalNotes(w)...)
	}
	return append(out, m.ctlProposalRows(w)...)
}

// ctlProposalRows lists the proposals, the newest first as the host answers: time, change and state, and below a
// rejected one the reason of the administrator.
func (m *Model) ctlProposalRows(w int) []string {
	t, pr := m.text, &m.ctl.props
	var out []string
	failed := false
	for _, p := range pr.list {
		state, tone := m.ctlState(p.State)
		if len(out) == 0 {
			out = append(out, "")
		}
		out = append(out, m.panelFields([]field{{m.proposalTime(p.Submitted), state + ": " + m.ctlKind(p), tone}}, w)...)
		if p.State == control.ProposalRejected && p.Message != "" {
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleText, t.Lookup(textCtlPropAdmin, kittui.Escape(p.Message)), w)...)
		}
		failed = failed || p.State == control.ProposalFailed
	}
	out = append(out, m.ctlProposalNotes(w)...)
	if failed {
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlPropFailedNote), w)...)
	}
	return out
}

// ctlProposalNotes say that the list is not complete.
func (m *Model) ctlProposalNotes(w int) []string {
	pr := &m.ctl.props
	var out []string
	for _, n := range []struct {
		on bool
		id kittui.TextID
	}{{pr.more, textCtlPropMore}, {pr.stacksGone, textCtlPropNoStacks}, {pr.stacksMore, textCtlPropStacksMore}, {pr.stacksPart, textCtlPropStacksPart}} {
		if n.on {
			out = append(out, m.wrapped(detailIndent, kittui.StyleHint, m.text.Lookup(n.id), w)...)
		}
	}
	return out
}

// stackLabel names a stack for a sentence: the engine follows in brackets unless it is the system one.
func stackLabel(name, engine string) string {
	if tag := engineTag(engine); tag != "" {
		return kittui.Escape(name) + " (" + kittui.Escape(tag) + ")"
	}
	return kittui.Escape(name)
}
