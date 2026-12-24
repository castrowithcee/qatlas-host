package controlview

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The actions of the view of a coupled host that may be proposed to. Each opens a form, the form leads to a question
// that names the host, and only the answer yes sends. No sudo: the host service sends it over the host channel.
const (
	ActCtlUpdates  kittui.ActionID = "ctlupdates"
	ActCtlRecipe   kittui.ActionID = "ctlrecipe"
	ActCtlService  kittui.ActionID = "ctlservice"
	ActCtlWithdraw kittui.ActionID = "ctlwithdraw"
)

// Hints are the keys of the open host view that propose; none for a host that gave this station the role read.
func (m *View) Hints() []kittui.Hint {
	if m.mv != nil {
		return m.moveHints()
	}
	hints := append(append(m.controlProposeHints(), m.controlHostHints()...), m.controlKeysHints()...)
	if h, ok := m.openHostEntry(); ok && m.mover() != nil && h.Stacks.Available && len(h.Stacks.Value.Stacks) > 0 {
		hints = append(hints, kittui.Hint{Action: ActCtlMove, Label: textKeyMove, Priority: 3})
	}
	return hints
}

// controlProposeHints are the proposing keys of Hints.
func (m *View) controlProposeHints() []kittui.Hint {
	if h, ok := m.openHostEntry(); !ok || !canPropose(h) {
		return nil
	}
	hints := []kittui.Hint{{Action: ActCtlUpdates, Label: textKeyCtlUpdates, Priority: 3}, {Action: ActCtlRecipe, Label: textKeyCtlRecipe, Priority: 3},
		{Action: ActCtlService, Label: textKeyCtlService, Priority: 3}}
	hints = append(hints, m.controlStackHints()...)
	hints = append(hints, m.stackDirectHints()...)
	if len(m.openProposals()) > 0 {
		hints = append(hints, kittui.Hint{Action: ActCtlWithdraw, Label: textKeyCtlWithdraw, Priority: 2})
	}
	return hints
}

// proposeActions are the keys of the open host view that open a proposal or a withdrawal.
var proposeActions = []kittui.ActionID{ActCtlUpdates, ActCtlRecipe, ActCtlService, ActCtlWithdraw, actUpdate, actDeploy, actStackRestart, ActCtlContainer, ActCtlCheck}

// openProposals are the proposals the host lists as open.
func (m *View) openProposals() []control.CoupledProposal {
	var open []control.CoupledProposal
	for _, p := range m.props.list {
		if p.State == control.ProposalOpen {
			open = append(open, p)
		}
	}
	return open
}

// controlAction runs a key of the open host view; handled is false for a key it has no action for.
func (m *View) Action(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	// Under a page of a move the keys of the host view do not act.
	if cmd, handled := m.moveAction(id); handled || m.mv != nil {
		return cmd, handled
	}
	return m.hostAction(id)
}

// hostAction runs a key of the list of the hosts or of the view of one.
func (m *View) hostAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if cmd, handled := m.controlKeysAction(id); handled {
		return cmd, true
	}
	if cmd, handled := m.controlOrderAction(id); handled {
		return cmd, true
	}
	h, ok := m.openHostEntry()
	switch {
	case !slices.Contains(proposeActions, id):
		return nil, false
	case !ok || !canPropose(h) || m.proposer() == nil:
		return nil, true
	case m.props.sending:
		m.Warn(m.Text().Lookup(textActionBusy))
		return nil, true
	}
	switch id {
	case actUpdate, actDeploy, actStackRestart:
		return m.openCtlStack(id), true
	case ActCtlContainer, ActCtlCheck:
		return m.openStackDirect(id), true
	case ActCtlUpdates:
		return m.openCtlUpdates(), true
	case ActCtlRecipe:
		return m.openCtlRecipe(), true
	case ActCtlService:
		title, lead := textTitleCtlService, textLeadCtlService
		if m.permitted(actionRestartService) {
			title, lead = textTitleCtlDirectService, textLeadCtlDirectService
		}
		return m.openCtlForm(formCtlService, title, lead,
			[]kittui.FormField{textField("service", textFieldCtlService, textHintCtlService, "")}), true
	}
	return m.openCtlWithdraw(), true
}

// openCtlForm opens a form of a proposal: its own fields and the optional reason.
func (m *View) openCtlForm(kind formKind, title, lead kittui.TextID, fields []kittui.FormField) tea.Cmd {
	if kind != formCtlWithdraw {
		fields = append(fields, textField("reason", textFieldCtlReason, textHintCtlReason, ""))
	}
	m.OpenForm(&Form{kind: kind, Title: title, Lead: lead, Fields: fields, direct: m.permittedActions()})
	return nil
}

// openCtlWithdraw offers the open proposals.
func (m *View) openCtlWithdraw() tea.Cmd {
	var choices []kittui.Choice
	for _, p := range m.openProposals() {
		label := m.proposalTime(p.Submitted) + "  " + m.ctlKind(p)
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(p.ID), Label: dataLabel(label)})
	}
	if len(choices) == 0 {
		m.Warn(m.Text().Lookup(textCtlNoOpen))
		return nil
	}
	return m.openCtlForm(formCtlWithdraw, textTitleCtlWithdraw, textLeadCtlWithdraw,
		[]kittui.FormField{choiceField("proposal", textFieldCtlPropFor, textHintCtlPropFor, choices, string(choices[0].ID))})
}

// unitName is the full name of one service.
var unitName = regexp.MustCompile(`^[A-Za-z0-9:_.\\@][A-Za-z0-9:_.\\@-]*\.service$`)

// ValidUnit says name is one, as hostservices.ValidUnit does on a host. That package does not build for every system.
func ValidUnit(name string) bool {
	return len(name) <= 255 && unitName.MatchString(name) && !strings.HasSuffix(name, "@.service")
}

// validCtlReason says the reason is allowed: printable text of at most the length the host takes.
func validCtlReason(s string) bool {
	return utf8.RuneCountInString(s) <= control.ProposalMaxReasonChars && strings.IndexFunc(s, unicode.IsControl) < 0
}

// submitCtlForm takes the values of a saved form of a change or a withdrawal.
func (m *View) submitCtlForm(f *Form, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, host := m.Text(), kittui.Escape(m.props.host)
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	a := control.ControlProposeArgs{Host: m.props.host, Reason: text("reason")}
	switch f.kind {
	case formCtlWithdraw:
		return m.askCtlWithdraw(f, string(v["proposal"].Choice))
	case formCtlContainer:
		return m.submitStackDirect(f, string(v["container"].Choice))
	case formCtlCheck:
		return m.submitStackDirect(f, string(v["stack"].Choice))
	case formCtlUpdates:
		return m.askChange(f, m.updatesChange(a, string(v["what"].Choice)))
	case formCtlRecipe:
		return m.submitCtlRecipe(f, a, string(v["recipe"].Choice), v["what"].Choice == recipeConfigure)
	case formCtlRecipeSet:
		return m.submitRecipeSettings(f, v)
	case formCtlService:
		a.RestartService = text("service")
		c := ctlChange{args: a, question: t.Lookup(textAskCtlService, host, kittui.Escape(a.RestartService))}
		if !ValidUnit(a.RestartService) {
			c.problems = append(c.problems, m.bad("service", textProblemCtlUnit))
		}
		return m.askChange(f, c)
	}
	question := m.ctlStackArgs(f.kind, string(v["stack"].Choice), &a)
	if action := stackGrant[f.kind]; action != "" && m.stacksKnown() && validCtlReason(a.Reason) {
		return m.askStack(stackOrder{title: f.Title, action: action, engine: a.Engine, stack: a.Stack, proposal: &a, question: question})
	}
	return m.askChange(f, ctlChange{args: a, question: question})
}

// askChange opens the question before a change runs directly or is proposed, or shows what is wrong in the form.
func (m *View) askChange(f *Form, c ctlChange) tea.Cmd {
	t := m.Text()
	d, ok := m.directOf(c)
	ok = ok && m.mayRun(f, d.action)
	if !validCtlReason(c.args.Reason) {
		c.problems = append(c.problems, m.bad("reason", textProblemCtlReason))
	}
	if !ok && c.question == "" {
		c.problems = append(c.problems, m.bad("what", textProblemCtlSecurity))
	}
	switch {
	case len(c.problems) > 0:
		m.Problems(c.problems...)
		return nil
	case ok:
		return m.askDirect(f.Title, c, d)
	}
	m.DropForm()
	lead := c.lead
	if c.args.Reason != "" {
		lead = append(lead, t.Lookup(textCtlReasonLine, kittui.Escape(c.args.Reason)))
	}
	host := c.args.Host
	m.askCtl(f.Title, c.question, t.Lookup(textWhatCtlSend, kittui.Escape(host)), textAnswerCtlSend, dialogLines(lead),
		func() tea.Cmd { return m.sendCtl(host, false, c.args, "", "") })
	return nil
}

// askCtlWithdraw asks about the withdrawal of proposal id. A proposal for a stack goes to the deploy service of its
// engine, so the engine travels with it.
func (m *View) askCtlWithdraw(f *Form, id string) tea.Cmd {
	t, host := m.Text(), m.props.host
	m.DropForm()
	shown := kittui.Escape(host)
	var engine string
	if i := slices.IndexFunc(m.openProposals(), func(p control.CoupledProposal) bool { return p.ID == id }); i >= 0 {
		engine = m.openProposals()[i].Engine
	}
	m.askCtl(f.Title, t.Lookup(textAskCtlWithdraw, kittui.Escape(id), shown), t.Lookup(textWhatCtlWithdr, shown), textAnswerCtlWithd, nil,
		func() tea.Cmd { return m.sendCtl(host, true, control.ControlProposeArgs{}, id, engine) })
	return nil
}

// askCtl shows the question of a proposal or a withdrawal; only yes sends.
func (m *View) askCtl(title kittui.TextID, question, consequence string, answer kittui.TextID, lead []kittui.DialogLine, yes func() tea.Cmd) {
	m.Confirm(Question{Title: title, Text: question, Consequence: consequence, Lead: lead, Answer: answer}, yes)
}

// sendCtl sends a proposal, or withdraws proposal id, once, off the event loop. After a result that may have changed the
// host it reads the list in the same run; a failure that sent nothing does not.
func (m *View) sendCtl(host string, withdraw bool, a control.ControlProposeArgs, id, engine string) tea.Cmd {
	p, pr := m.proposer(), &m.props
	if p == nil || pr.sending {
		return nil
	}
	pr.sending = true
	gen, ctx := pr.gen, m.Ctx()
	return func() tea.Msg {
		var err error
		if withdraw {
			_, err = p.ControlWithdraw(ctx, control.ControlWithdrawArgs{Host: host, ID: id, Engine: engine})
		} else {
			_, err = p.ControlPropose(ctx, a)
		}
		msg := ctlSentMsg{ctlPropListMsg: ctlPropListMsg{gen: gen, host: host}, withdrawn: withdraw, err: err}
		if err == nil || isUnclear(err) {
			msg.res, msg.ctlPropListMsg.err = p.ControlProposals(ctx, host)
			msg.listed = true
		}
		return m.Deliver(func() { msg.applyTo(m) })
	}
}

func isUnclear(err error) bool {
	var remote *control.Error
	return errors.As(err, &remote) && remote.Code == control.CodeCoupledUnclear
}
