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
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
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
	return append(append(m.controlProposeHints(), m.controlHostHints()...), m.controlKeysHints()...)
}

// controlProposeHints are the proposing keys of Hints.
func (m *View) controlProposeHints() []kittui.Hint {
	if h, ok := m.openHostEntry(); !ok || !canPropose(h) {
		return nil
	}
	hints := []kittui.Hint{{Action: ActCtlUpdates, Label: textKeyCtlUpdates, Priority: 3}, {Action: ActCtlRecipe, Label: textKeyCtlRecipe, Priority: 3},
		{Action: ActCtlService, Label: textKeyCtlService, Priority: 3}}
	hints = append(hints, m.controlStackHints()...)
	if len(m.openProposals()) > 0 {
		hints = append(hints, kittui.Hint{Action: ActCtlWithdraw, Label: textKeyCtlWithdraw, Priority: 2})
	}
	return hints
}

// proposeActions are the keys of the open host view that open a proposal or a withdrawal.
var proposeActions = []kittui.ActionID{ActCtlUpdates, ActCtlRecipe, ActCtlService, ActCtlWithdraw, actUpdate, actDeploy, actStackRestart}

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
	case ActCtlUpdates:
		return m.openCtlForm(formCtlUpdates, textTitleCtlUpdates, textLeadCtlUpdates, nil), true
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
	return m.ask(kind, title, lead, fields)
}

// openCtlRecipe offers the recipes that can be proposed without settings.
func (m *View) openCtlRecipe() tea.Cmd {
	var choices []kittui.Choice
	for _, name := range recipes.Default().Names() {
		if recipes.CheckElsewhere(name) == nil {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(name), Label: dataLabel(name)})
		}
	}
	if len(choices) == 0 {
		m.Warn(m.Text().Lookup(textCtlNoRecipes))
		return nil
	}
	return m.openCtlForm(formCtlRecipe, textTitleCtlRecipe, textLeadCtlRecipe,
		[]kittui.FormField{choiceField("recipe", textFieldCtlRecipe, textHintCtlRecipe, choices, string(choices[0].ID))})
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

// submitCtlForm checks a saved form and opens the question that names the host.
func (m *View) submitCtlForm(f *Form, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, host := m.Text(), m.props.host
	shown := kittui.Escape(host)
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	a := control.ControlProposeArgs{Host: host, Reason: text("reason")}
	var question string
	var problems []kittui.FormProblem
	switch f.kind {
	case formCtlUpdates:
		a.Updates, question = true, t.Lookup(textAskCtlUpdates, shown)
	case formCtlRecipe:
		a.Recipe = string(v["recipe"].Choice)
		question = t.Lookup(textAskCtlRecipe, shown, kittui.Escape(a.Recipe))
	case formCtlService:
		a.RestartService = text("service")
		question = t.Lookup(textAskCtlService, shown, kittui.Escape(a.RestartService))
		if !ValidUnit(a.RestartService) {
			problems = append(problems, m.bad("service", textProblemCtlUnit))
		}
	case formCtlWithdraw:
		return m.askCtlWithdraw(f, string(v["proposal"].Choice))
	default:
		question = m.ctlStackArgs(f.kind, string(v["stack"].Choice), &a)
	}
	if d, ok := directOf(a); ok && len(problems) == 0 && validCtlReason(a.Reason) && m.permitted(d.action) {
		return m.askDirect(a, d)
	}
	return m.confirmCtl(f, a, question, problems)
}

// confirmCtl checks the reason and opens the question of a proposal that names the host.
func (m *View) confirmCtl(f *Form, a control.ControlProposeArgs, question string, problems []kittui.FormProblem) tea.Cmd {
	t, host := m.Text(), a.Host
	shown := kittui.Escape(host)
	if !validCtlReason(a.Reason) {
		problems = append(problems, m.bad("reason", textProblemCtlReason))
	}
	if len(problems) > 0 {
		m.Problems(problems...)
		return nil
	}
	m.DropForm()
	var lead []kittui.DialogLine
	if a.Reason != "" {
		lead = dialogLines([]string{t.Lookup(textCtlReasonLine, kittui.Escape(a.Reason))})
	}
	m.askCtl(f.Title, question, t.Lookup(textWhatCtlSend, shown), textAnswerCtlSend, lead, func() tea.Cmd { return m.sendCtl(host, false, a, "", "") })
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
