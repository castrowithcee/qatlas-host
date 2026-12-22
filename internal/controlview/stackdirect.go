package controlview

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The actions on stacks a coupled host permits this station. Restart and update are proposed where the host does not
// permit them; the restart of one container and the update check have no proposal. Whether an action runs directly is
// read from the host again before the question, and the command that runs it never sends a proposal instead.
const (
	ActCtlContainer kittui.ActionID = "ctlcontainer"
	ActCtlCheck     kittui.ActionID = "ctlcheck"
)

// stackGrant is the action of the host behind a form of a stack.
var stackGrant = map[formKind]string{
	formCtlRestart: control.GrantActionStackRestart, formCtlUpdate: control.GrantActionUpdateRun,
	formCtlContainer: control.GrantActionContainerRestart, formCtlCheck: control.GrantActionUpdateCheck,
}

// grantWords are the actions on a stack in words.
var grantWords = map[string]kittui.TextID{
	control.GrantActionStackRestart: textCtlGrantRestart, control.GrantActionContainerRestart: textCtlGrantContainer,
	control.GrantActionUpdateCheck: textCtlGrantCheck, control.GrantActionUpdateRun: textCtlGrantUpdate,
}

// stacksKnown says the host answered what it permits on its stacks; a host of an earlier release did not.
func (m *View) stacksKnown() bool {
	return m.permitter() != nil && m.props.direct.read && m.props.direct.allowedErr == nil
}

// permittedStacks are the stacks the station may run action on, as last read.
func (m *View) permittedStacks(action string) []control.StationStackAllowed {
	var out []control.StationStackAllowed
	for _, s := range m.props.direct.allowed.Stacks {
		if slices.Contains(s.Actions, action) && (action != control.GrantActionContainerRestart || len(s.Containers) > 0) {
			out = append(out, s)
		}
	}
	return out
}

func stackOf(res control.StationStackAllowedResult, engine, stack string) control.StationStackAllowed {
	for _, s := range res.Stacks {
		if s.Engine == engine && s.Stack == stack {
			return s
		}
	}
	return control.StationStackAllowed{}
}

// stackDirectHints are the keys of the actions without a proposal; each only where the host permits it for a stack.
func (m *View) stackDirectHints() []kittui.Hint {
	var hints []kittui.Hint
	if len(m.permittedStacks(control.GrantActionContainerRestart)) > 0 {
		hints = append(hints, kittui.Hint{Action: ActCtlContainer, Label: textKeyCtlContainer, Priority: 3})
	}
	if len(m.permittedStacks(control.GrantActionUpdateCheck)) > 0 {
		hints = append(hints, kittui.Hint{Action: ActCtlCheck, Label: textKeyCtlCheck, Priority: 3})
	}
	return hints
}

// openStackDirect opens the form of an action without a proposal, or says why there is none.
func (m *View) openStackDirect(id kittui.ActionID) tea.Cmd {
	kind, title, lead, none, field, label := formCtlContainer, textTitleCtlStContainer, textLeadCtlStContainer, textCtlNoContainer, "container", textFieldCtlContainer
	if id == ActCtlCheck {
		kind, title, lead, none, field, label = formCtlCheck, textTitleCtlStCheck, textLeadCtlStCheck, textCtlNoCheck, "stack", textFieldCtlStack
	}
	var choices []kittui.Choice
	for _, s := range m.permittedStacks(stackGrant[kind]) {
		if kind == formCtlCheck {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(s.Engine + " " + s.Stack), Label: dataLabel(stackLabel(s.Stack, s.Engine))})
			continue
		}
		for _, c := range s.Containers {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(s.Engine + " " + s.Stack + " " + c),
				Label: dataLabel(kittui.Escape(c) + ", " + stackLabel(s.Stack, s.Engine))})
		}
	}
	switch {
	case !m.props.direct.read:
		m.Warn(m.Text().Lookup(textCtlPermReading))
	case len(choices) == 0:
		m.Warn(m.Text().Lookup(none))
	default:
		m.OpenForm(&Form{kind: kind, Title: title, Lead: lead,
			Fields: []kittui.FormField{choiceField(field, label, textHintCtlStackChoice, choices, string(choices[0].ID))}})
	}
	return nil
}

// stackOrder is one action on a stack as a form names it, with the proposal it becomes where it is not permitted.
type stackOrder struct {
	title                    kittui.TextID
	action                   string
	engine, stack, container string
	// proposal is nil for an action without one, question the question before it.
	proposal *control.ControlProposeArgs
	question string
}

// askStack reads what the host permits now and then asks to run o directly or to propose it.
func (m *View) askStack(o stackOrder) tea.Cmd {
	p, pr := m.permitter(), &m.props
	m.DropForm()
	if p == nil || pr.sending {
		return nil
	}
	pr.sending = true
	m.Note(m.Text().Lookup(textCtlPermReading))
	gen, host, ctx := pr.gen, pr.host, m.Ctx()
	return func() tea.Msg {
		res, err := p.ControlStackAllowed(ctx, host)
		return m.Deliver(func() {
			if !(ctlPropListMsg{gen: gen, host: host}).current(m) {
				return
			}
			m.props.sending = false
			m.Note("")
			if err == nil {
				m.props.direct.allowed, m.props.direct.allowedErr = res, nil
			}
			m.askStackOrder(o, res, err)
		})
	}
}

func (m *View) askStackOrder(o stackOrder, res control.StationStackAllowedResult, err error) {
	t, host := m.Text(), m.props.host
	shownHost, stack := kittui.Escape(host), stackLabel(o.stack, o.engine)
	s := stackOf(res, o.engine, o.stack)
	allowed := err == nil && slices.Contains(s.Actions, o.action) && (o.container == "" || slices.Contains(s.Containers, o.container))
	if allowed {
		cmd, question := "restart-stack", t.Lookup(textAskCtlDirectStRestart, stack, shownHost)
		switch o.action {
		case control.GrantActionUpdateRun:
			cmd, question = "update-stack", t.Lookup(textAskCtlDirectStUpdate, stack, shownHost)
		case control.GrantActionContainerRestart:
			cmd, question = "restart-container", t.Lookup(textAskCtlDirectStContainer, kittui.Escape(o.container), stack, shownHost)
		case control.GrantActionUpdateCheck:
			cmd, question = "check-stack", t.Lookup(textAskCtlDirectStCheck, stack, shownHost)
		}
		args := []string{"control", "propose", cmd, o.stack}
		if o.container != "" {
			args = append(args, o.container)
		}
		args = append(args, "--engine="+o.engine, "--host="+host, "--confirm", "--output", "json")
		if o.proposal != nil {
			args = append(args, "--direct-only")
		}
		m.AskCommand(Question{Title: o.title, Text: question, Consequence: t.Lookup(textWhatCtlDirect, shownHost), Answer: textAnswerCtlDirect},
			Command{Args: args, Live: true, Done: m.stackDone(host)})
		return
	}
	why := textCtlStNotPermitted
	if err != nil && !unsupported(err) {
		why = textCtlStUnread
	}
	if o.proposal == nil {
		m.Notice(t.Lookup(textCtlStNothingTitle, shownHost), dialogLines([]string{t.Lookup(why), t.Lookup(textCtlStNothingSent)}))
		return
	}
	a := *o.proposal
	lead := []string{t.Lookup(why)}
	if a.Reason != "" {
		lead = append(lead, t.Lookup(textCtlReasonLine, kittui.Escape(a.Reason)))
	}
	m.askCtl(o.title, o.question, t.Lookup(textWhatCtlSend, shownHost), textAnswerCtlSend, dialogLines(lead),
		func() tea.Cmd { return m.sendCtl(host, false, a, "", "") })
}

// stackDone shows how the command of an action on a stack ended and reads the proposals and orders again.
func (m *View) stackDone(host string) func([]byte, error) tea.Cmd {
	return func(out []byte, err error) tea.Cmd {
		var v struct {
			Run string `json:"run"`
			control.StationOrderResult
		}
		t := m.Text()
		if !decode(out, &v) || v.Run == "" {
			m.CommandFailed(textCtlDirectFailed, out, err)
		} else {
			title, lines := m.directOutcome(v.Bounded())
			if v.State == control.StationOrderFailed && v.Reason == control.OrderReasonRefused {
				lines = []string{t.Lookup(textCtlStRefused)}
			}
			m.Notice(t.Lookup(title, kittui.Escape(host)), dialogLines(lines))
		}
		return tea.Batch(m.readProposals(), m.readDirect())
	}
}

// submitStackDirect takes the choice of a form of an action without a proposal.
func (m *View) submitStackDirect(f *Form, choice string) tea.Cmd {
	parts := append(strings.Fields(choice), "", "", "")
	return m.askStack(stackOrder{title: f.Title, action: stackGrant[f.kind], engine: parts[0], stack: parts[1], container: parts[2]})
}

// grantedWords are the actions in words; one this version does not know shows as it came.
func (m *View) grantedWords(actions []string) string {
	words := make([]string, len(actions))
	for i, a := range actions {
		words[i] = kittui.Escape(a)
		if id, ok := grantWords[a]; ok {
			words[i] = m.Text().Lookup(id)
		}
	}
	return strings.Join(words, ", ")
}
