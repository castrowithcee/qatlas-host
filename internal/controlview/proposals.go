package controlview

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// The section Proposals of the view of a coupled host lists what this station proposed there. The host answers the
// list each time, nothing is kept here. The list is read when the view opens and on reload, never twice at once.

// Proposer asks a coupled host about the proposals of this station through the host service. A HostsReader
// may implement it; the view of a host offers proposals only then.
type Proposer interface {
	ControlProposals(ctx context.Context, host string) (control.ControlProposalsResult, error)
	ControlPropose(ctx context.Context, args control.ControlProposeArgs) (control.StationProposal, error)
	ControlWithdraw(ctx context.Context, args control.ControlWithdrawArgs) (control.StationProposal, error)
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
	direct  ctlDirect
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

func (m *View) proposer() Proposer {
	p, _ := m.Source().(Proposer)
	return p
}

// canPropose says the pairing gives this station the role that may propose, and the host let it in already.
func canPropose(h control.HostEntry) bool { return h.Role == pairtoken.RolePropose && !waiting(h) }

// openHostEntry is the host whose view is open.
func (m *View) openHostEntry() (control.HostEntry, bool) {
	h, ok := m.byID[m.openID]
	return h, ok && m.open
}

// startProposals begins the state of a view that was just opened and reads the list of a host that may propose.
func (m *View) startProposals() tea.Cmd {
	m.props = ctlProps{gen: m.props.gen + 1}
	if h, ok := m.openHostEntry(); ok && canPropose(h) {
		m.props.host = h.Name
		return tea.Batch(m.readProposals(), m.readDirect())
	}
	return nil
}

// readProposals reads the list off the event loop; one under way is not started twice.
func (m *View) readProposals() tea.Cmd {
	p, pr := m.proposer(), &m.props
	if pr.reading || pr.host == "" {
		return nil
	}
	if p == nil {
		pr.read, pr.err = true, errNoHostsReader
		return nil
	}
	pr.reading = true
	gen, host, ctx := pr.gen, pr.host, m.Ctx()
	return func() tea.Msg {
		res, err := p.ControlProposals(ctx, host)
		return m.Deliver(func() { ctlPropListMsg{gen: gen, host: host, res: res, err: err}.applyTo(m) })
	}
}

// current says an answer belongs to the host view that is open now.
func (msg ctlPropListMsg) current(m *View) bool {
	h, ok := m.openHostEntry()
	return ok && msg.gen == m.props.gen && msg.host == h.Name
}

func (msg ctlPropListMsg) applyTo(m *View) {
	if !msg.current(m) {
		return
	}
	m.props.reading = false
	m.takeList(msg)
}

func (m *View) takeList(msg ctlPropListMsg) {
	pr := &m.props
	pr.read, pr.err = true, msg.err
	if msg.err == nil {
		pr.list, pr.more = msg.res.Merged(), msg.res.More
		pr.stacksGone, pr.stacksMore, pr.stacksPart = msg.res.StacksUnavailable, msg.res.StackMore, msg.res.StackUnanswered
	}
}

func (msg ctlSentMsg) applyTo(m *View) {
	t, host := m.Text(), kittui.Escape(msg.host)
	if msg.err == nil {
		m.Settle("ctl.send:" + msg.host)
	}
	title, note := textCtlSentTitle, textCtlSentNote
	if msg.withdrawn {
		title, note = textCtlWithdrawnTitle, textCtlWithdrawnNote
	}
	if !msg.current(m) {
		// The view is gone, so the result shows in the status line and never over what is open now.
		if msg.err == nil {
			m.Note(t.Lookup(title, host))
			return
		}
		why, _ := m.ctlFailure(msg.err)
		m.WarnAbout("ctl.send:"+msg.host, t.Lookup(textCtlFailTitle, host)+" "+why)
		return
	}
	m.props.sending = false
	if msg.listed {
		m.props.reading = false
		m.takeList(msg.ctlPropListMsg)
	}
	if msg.err != nil {
		why, next := m.ctlFailure(msg.err)
		m.Notice(t.Lookup(textCtlFailTitle, host), []kittui.DialogLine{{Text: why, Style: kittui.StyleWarn}, {Text: next, Style: kittui.StyleHint}})
		return
	}
	m.Notice(t.Lookup(title, host), dialogLines([]string{t.Lookup(note)}))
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
	control.CodeCoupledWaiting:     {why: textCtlWhyWaiting, next: textCtlNextWaiting},
	control.CodeCoupledTimeout:     {why: textCtlWhyTimedOut, next: textCtlNextAgain},
	control.CodeCoupledInvalid:     {why: textCtlWhyBadAnswer, next: textCtlNextVersion},
	control.CodeCoupledUnsupported: {why: textCtlWhyUnsupported, next: textCtlNextUpdate},
	control.CodeCoupledRefused:     {why: textCtlWhyRefused, next: textCtlNextRefused, msg: true},
	control.CodeCoupledUnclear:     {why: textCtlWhyUnclear, next: textCtlNextList},
	control.CodeHostKeyMismatch:    {why: textCtlWhyKeyChanged, next: textCtlNextKey},
	control.CodeInvalid:            {why: textCtlWhyInvalidArgs, next: textCtlNextFix, msg: true},
}

// ctlFailure is the explanation and the next step of a failed call. A text of the host is escaped.
func (m *View) ctlFailure(err error) (why, next string) {
	t := m.Text()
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
func (m *View) ctlKind(p control.CoupledProposal) string {
	t, arg := m.Text(), ""
	if len(p.Args) > 0 {
		arg = kittui.Escape(p.Args[0])
	}
	if id, ok := stackKinds[p.Action]; ok {
		return t.Lookup(id, stackLabel(p.Stack, p.Engine))
	}
	if p.Profile != nil {
		return m.profileKind(*p.Profile)
	}
	switch {
	case p.Action == actionUpgrade:
		return t.Lookup(textCtlKindUpdates)
	case p.Action == actionSecurity && arg == "":
		return t.Lookup(textCtlKindSecurity)
	case p.Action == actionRefresh:
		return t.Lookup(textCtlKindRefresh)
	case p.Action == actionInstall && arg != "":
		return m.withSettings(t.Lookup(textCtlKindRecipe, arg), p.Args[1:])
	case p.Action == actionConfigure && arg != "":
		return m.withSettings(t.Lookup(textCtlKindRecipeSet, arg), p.Args[1:])
	case p.Action == actionRestartService && arg != "":
		return t.Lookup(textCtlKindService, arg)
	}
	return t.Lookup(textCtlKindOther, kittui.Escape(p.Action+" "+strings.Join(p.Args, " ")))
}

// withSettings adds the settings of a recipe to its change in words.
func (m *View) withSettings(kind string, settings []string) string {
	if len(settings) == 0 {
		return kind
	}
	return kind + " (" + kittui.Escape(strings.Join(settings, ", ")) + ")"
}

// stackKinds are the changes of a proposal for a stack, by the action Merged gives it.
var stackKinds = map[string]kittui.TextID{"stack." + control.StackActionRestart: textCtlKindRestart,
	"stack." + control.StackActionUpdate: textCtlKindUpdate, "stack." + control.StackActionDeploy: textCtlKindDeploy}

// ctlState is the state of a proposal in words and its tone.
func (m *View) ctlState(state string) (string, kittui.TextStyle) {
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
	return m.Text().Lookup(id), tone
}

// controlProposalLines is the section Proposals: the list of a host that may propose, one sentence for a host that
// may not.
func (m *View) controlProposalLines(h control.HostEntry, w int) []string {
	t, pr := m.Text(), &m.props
	if !canPropose(h) {
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textCtlPropRead), w)
	}
	out := m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlPropNote), w)
	out = append(out, m.ctlOrderRows(w)...)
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
func (m *View) ctlProposalRows(w int) []string {
	t, pr := m.Text(), &m.props
	var out []string
	failed := false
	for _, p := range pr.list {
		state, tone := m.profileState(p)
		if len(out) == 0 {
			out = append(out, "")
		}
		out = append(out, m.panelFields([]field{{m.proposalTime(p.Submitted), state + ": " + m.ctlKind(p), tone}}, w)...)
		if p.Profile != nil && p.Profile.Rest {
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textProfRestNote), w)...)
		}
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

func (m *View) proposalTime(t time.Time) string {
	if t.IsZero() {
		return m.Text().Lookup(textNoValue)
	}
	return t.In(m.Loc()).Format(lastRunLayout)
}

// ctlProposalNotes say that the list is not complete.
func (m *View) ctlProposalNotes(w int) []string {
	pr := &m.props
	var out []string
	for _, n := range []struct {
		on bool
		id kittui.TextID
	}{{pr.more, textCtlPropMore}, {pr.stacksGone, textCtlPropNoStacks}, {pr.stacksMore, textCtlPropStacksMore}, {pr.stacksPart, textCtlPropStacksPart}} {
		if n.on {
			out = append(out, m.wrapped(detailIndent, kittui.StyleHint, m.Text().Lookup(n.id), w)...)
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
