package tui

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The actions of the view of a coupled host that may be proposed to. Each opens a form, the form leads to a question
// that names the host, and only the answer yes sends. No sudo: the host service sends it over the host channel.
const (
	actCtlUpdates  kittui.ActionID = "ctlupdates"
	actCtlRecipe   kittui.ActionID = "ctlrecipe"
	actCtlService  kittui.ActionID = "ctlservice"
	actCtlWithdraw kittui.ActionID = "ctlwithdraw"
)

const (
	formCtlUpdates  formKind = 980
	formCtlRecipe   formKind = 981
	formCtlService  formKind = 982
	formCtlWithdraw formKind = 983
)

// The forms of the proposals for a stack; they follow formCtlWithdraw and formCtlRoute.
const (
	formCtlRestart formKind = 987
	formCtlUpdate  formKind = 988
	formCtlDeploy  formKind = 989
)

func controlKeys() []kittui.Action {
	return []kittui.Action{act(actCtlUpdates, kittui.LevelLetter, textKeyCtlUpdates, "I"), act(actCtlRecipe, kittui.LevelLetter, textKeyCtlRecipe, "p"),
		act(actCtlService, kittui.LevelLetter, textKeyCtlService, "S"), act(actCtlWithdraw, kittui.LevelLetter, textKeyCtlWithdraw, "x"), controlRouteKey()}
}

// controlHints are the keys of the open host view that propose; none for a host that gave this station the role read.
func (m *Model) controlHints() []kittui.Hint {
	return append(append(m.controlProposeHints(), m.controlHostHints()...), m.controlKeysHints()...)
}

// controlProposeHints are the proposing keys of controlHints.
func (m *Model) controlProposeHints() []kittui.Hint {
	if h, ok := m.openHostEntry(); !ok || !canPropose(h) {
		return nil
	}
	hints := []kittui.Hint{{Action: actCtlUpdates, Label: textKeyCtlUpdates, Priority: 3}, {Action: actCtlRecipe, Label: textKeyCtlRecipe, Priority: 3},
		{Action: actCtlService, Label: textKeyCtlService, Priority: 3}}
	hints = append(hints, m.controlStackHints()...)
	if len(m.openProposals()) > 0 {
		hints = append(hints, kittui.Hint{Action: actCtlWithdraw, Label: textKeyCtlWithdraw, Priority: 2})
	}
	return hints
}

// proposeActions are the keys of the open host view that open a proposal or a withdrawal.
var proposeActions = []kittui.ActionID{actCtlUpdates, actCtlRecipe, actCtlService, actCtlWithdraw, actUpdate, actDeploy, actStackRestart}

// openProposals are the proposals the host lists as open.
func (m *Model) openProposals() []control.CoupledProposal {
	var open []control.CoupledProposal
	for _, p := range m.ctl.props.list {
		if p.State == control.ProposalOpen {
			open = append(open, p)
		}
	}
	return open
}

// controlAction runs a key of the open host view; handled is false for a key it has no action for.
func (m *Model) controlAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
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
	case m.ctl.props.sending:
		m.warn(m.text.Lookup(textActionBusy))
		return nil, true
	}
	switch id {
	case actUpdate, actDeploy, actStackRestart:
		return m.openCtlStack(id), true
	case actCtlUpdates:
		return m.openCtlForm(formCtlUpdates, textTitleCtlUpdates, textLeadCtlUpdates, nil), true
	case actCtlRecipe:
		return m.openCtlRecipe(), true
	case actCtlService:
		return m.openCtlForm(formCtlService, textTitleCtlService, textLeadCtlService,
			[]kittui.FormField{textField("service", textFieldCtlService, textHintCtlService, "")}), true
	}
	return m.openCtlWithdraw(), true
}

// openCtlForm opens a form of a proposal: its own fields and the optional reason.
func (m *Model) openCtlForm(kind formKind, title, lead kittui.TextID, fields []kittui.FormField) tea.Cmd {
	if kind != formCtlWithdraw {
		fields = append(fields, textField("reason", textFieldCtlReason, textHintCtlReason, ""))
	}
	f := m.newSettingsForm(kind, title, fields)
	if f != nil {
		f.form.SetLead(lead)
	}
	return m.openForm(f)
}

// openCtlRecipe offers the recipes that can be proposed without settings.
func (m *Model) openCtlRecipe() tea.Cmd {
	var choices []kittui.Choice
	for _, name := range recipes.Default().Names() {
		if recipes.CheckElsewhere(name) == nil {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(name), Label: dataLabel(name)})
		}
	}
	if len(choices) == 0 {
		m.warn(m.text.Lookup(textCtlNoRecipes))
		return nil
	}
	return m.openCtlForm(formCtlRecipe, textTitleCtlRecipe, textLeadCtlRecipe,
		[]kittui.FormField{choiceField("recipe", textFieldCtlRecipe, textHintCtlRecipe, choices, string(choices[0].ID))})
}

// openCtlWithdraw offers the open proposals.
func (m *Model) openCtlWithdraw() tea.Cmd {
	var choices []kittui.Choice
	for _, p := range m.openProposals() {
		label := m.proposalTime(p.Submitted) + "  " + m.ctlKind(p)
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(p.ID), Label: dataLabel(label)})
	}
	if len(choices) == 0 {
		m.warn(m.text.Lookup(textCtlNoOpen))
		return nil
	}
	return m.openCtlForm(formCtlWithdraw, textTitleCtlWithdraw, textLeadCtlWithdraw,
		[]kittui.FormField{choiceField("proposal", textFieldCtlPropFor, textHintCtlPropFor, choices, string(choices[0].ID))})
}

// validCtlReason says the reason is allowed: printable text of at most the length the host takes.
func validCtlReason(s string) bool {
	return utf8.RuneCountInString(s) <= control.ProposalMaxReasonChars && strings.IndexFunc(s, unicode.IsControl) < 0
}

// submitCtlForm checks a saved form and opens the question that names the host.
func (m *Model) submitCtlForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, host := m.text, m.ctl.props.host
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
		if hostservices.ValidUnit(a.RestartService) != nil {
			problems = append(problems, m.bad("service", textProblemCtlUnit))
		}
	case formCtlWithdraw:
		return m.askCtlWithdraw(f, string(v["proposal"].Choice))
	default:
		question = m.ctlStackArgs(f.kind, string(v["stack"].Choice), &a)
	}
	return m.confirmCtl(f, a, question, problems)
}

// confirmCtl checks the reason and opens the question of a proposal that names the host.
func (m *Model) confirmCtl(f *settingsForm, a control.ControlProposeArgs, question string, problems []kittui.FormProblem) tea.Cmd {
	t, host := m.text, a.Host
	shown := kittui.Escape(host)
	if !validCtlReason(a.Reason) {
		problems = append(problems, m.bad("reason", textProblemCtlReason))
	}
	if len(problems) > 0 {
		f.problems(problems...)
		return nil
	}
	m.dropForm()
	var lead []kittui.DialogLine
	if a.Reason != "" {
		lead = dialogLines([]string{t.Lookup(textCtlReasonLine, kittui.Escape(a.Reason))})
	}
	m.askCtl(f.title, question, t.Lookup(textWhatCtlSend, shown), textAnswerCtlSend, lead, func() tea.Cmd { return m.sendCtl(host, false, a, "", "") })
	return nil
}

// askCtlWithdraw asks about the withdrawal of proposal id. A proposal for a stack goes to the deploy service of its
// engine, so the engine travels with it.
func (m *Model) askCtlWithdraw(f *settingsForm, id string) tea.Cmd {
	t, host := m.text, m.ctl.props.host
	m.dropForm()
	shown := kittui.Escape(host)
	var engine string
	if i := slices.IndexFunc(m.openProposals(), func(p control.CoupledProposal) bool { return p.ID == id }); i >= 0 {
		engine = m.openProposals()[i].Engine
	}
	m.askCtl(f.title, t.Lookup(textAskCtlWithdraw, kittui.Escape(id), shown), t.Lookup(textWhatCtlWithdr, shown), textAnswerCtlWithd, nil,
		func() tea.Cmd { return m.sendCtl(host, true, control.ControlProposeArgs{}, id, engine) })
	return nil
}

// askCtl shows the question of a proposal or a withdrawal; only yes sends.
func (m *Model) askCtl(title kittui.TextID, question, consequence string, answer kittui.TextID, lead []kittui.DialogLine, yes func() tea.Cmd) {
	dialog, err := m.newDialog(kittui.DialogSpec{Title: title, Question: question, Consequence: consequence, Details: lead,
		Answers: []kittui.Answer{{Action: actYes, Label: answer}, {Action: actNo, Label: textAnswerCancel}},
		Default: actNo, Keys: kittui.DialogKeys{Enter: actEnter}})
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(title), dialog: dialog, yes: yes}
}

// sendCtl sends a proposal, or withdraws proposal id, once, off the event loop. After a result that may have changed the
// host it reads the list in the same run; a failure that sent nothing does not.
func (m *Model) sendCtl(host string, withdraw bool, a control.ControlProposeArgs, id, engine string) tea.Cmd {
	p, pr := m.proposer(), &m.ctl.props
	if p == nil || pr.sending {
		return nil
	}
	pr.sending = true
	gen, ctx := pr.gen, m.ctx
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
		return msg
	}
}

func isUnclear(err error) bool {
	var remote *control.Error
	return errors.As(err, &remote) && remote.Code == control.CodeCoupledUnclear
}
