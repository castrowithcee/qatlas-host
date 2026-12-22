package controlview

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The proposals for a stack: restart, update and deploy. Each opens a form that names the stack among those the host
// reported, then the question every proposal asks. The stack is chosen in the form, so any number of stacks works.

// stackProposals are the proposals for a stack by their action.
var stackProposals = map[kittui.ActionID]struct {
	kind             formKind
	action           string
	key, title, lead kittui.TextID
	offered          func(control.StationStack) bool
	none             kittui.TextID
	ask              kittui.TextID
}{
	actStackRestart: {formCtlRestart, control.StackActionRestart, textKeyCtlStRestart, textTitleCtlStRestart, textLeadCtlStRestart,
		func(s control.StationStack) bool {
			return s.State != control.StationStackRemoved && s.State != control.StationStackNotDeployed
		}, textCtlNoStack, textAskCtlStRestart},
	actUpdate: {formCtlUpdate, control.StackActionUpdate, textKeyCtlStUpdate, textTitleCtlStUpdate, textLeadCtlStUpdate,
		hasUpdate, textCtlNoStackUpdate, textAskCtlStUpdate},
	actDeploy: {formCtlDeploy, control.StackActionDeploy, textKeyCtlStDeploy, textTitleCtlStDeploy, textLeadCtlStDeploy,
		func(s control.StationStack) bool { return s.State != control.StationStackRemoved }, textCtlNoStack, textAskCtlStDeploy},
}

// stackProposalActions are the keys of stackProposals in the order of their hints.
var stackProposalActions = []kittui.ActionID{actStackRestart, actUpdate, actDeploy}

// hasUpdate says the host offers an update within the rule of the stack.
func hasUpdate(s control.StationStack) bool {
	return slices.ContainsFunc(s.Versions, func(v control.StationStackVersion) bool { return v.Update != "" })
}

// stackKindAction is the action of a form of a proposal for a stack, empty for any other form.
func stackKindAction(kind formKind) (kittui.ActionID, bool) {
	for id, p := range stackProposals {
		if p.kind == kind {
			return id, true
		}
	}
	return "", false
}

// offeredStacks are the stacks of the open host that the action may be proposed for.
func (m *View) offeredStacks(id kittui.ActionID) []control.StationStack {
	h, ok := m.openHostEntry()
	if !ok || !h.Stacks.Available {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(h.Stacks.Value.Stacks), func(s control.StationStack) bool { return !stackProposals[id].offered(s) })
}

// controlStackHints are the keys of the proposals for a stack; Update only where the host offers one.
func (m *View) controlStackHints() []kittui.Hint {
	var hints []kittui.Hint
	for _, id := range stackProposalActions {
		if len(m.offeredStacks(id)) > 0 {
			hints = append(hints, kittui.Hint{Action: id, Label: stackProposals[id].key, Priority: 3})
		}
	}
	return hints
}

// stackChoiceID carries the engine with the name, which no name has: a name has no space.
func stackChoiceID(s control.StationStack) kittui.ChoiceID {
	return kittui.ChoiceID(s.Engine + " " + s.Name)
}

// openCtlStack opens the form of a proposal for a stack; without a stack it offers, it says so.
func (m *View) openCtlStack(id kittui.ActionID) tea.Cmd {
	p := stackProposals[id]
	stacks := m.offeredStacks(id)
	if len(stacks) == 0 {
		m.Warn(m.Text().Lookup(p.none))
		return nil
	}
	choices := make([]kittui.Choice, len(stacks))
	for i, s := range stacks {
		word, _ := m.stackWord(s.State)
		choices[i] = kittui.Choice{ID: stackChoiceID(s), Label: dataLabel(stackLabel(s.Name, s.Engine) + ", " + word)}
	}
	title, lead := p.title, p.lead
	if m.stacksKnown() {
		switch p.kind {
		case formCtlRestart:
			title, lead = textTitleCtlStRunRestart, textLeadCtlStRunRestart
		case formCtlUpdate:
			title, lead = textTitleCtlStRunUpdate, textLeadCtlStRunUpdate
		}
	}
	return m.openCtlForm(p.kind, title, lead,
		[]kittui.FormField{choiceField("stack", textFieldCtlStack, textHintCtlStack, choices, string(choices[0].ID))})
}

// ctlStackArgs fills the arguments of a proposal for the stack of choice and returns the question that names it.
func (m *View) ctlStackArgs(kind formKind, choice string, a *control.ControlProposeArgs) string {
	id, _ := stackKindAction(kind)
	engine, name, _ := strings.Cut(choice, " ")
	a.Stack, a.Engine, a.StackAction = name, engine, stackProposals[id].action
	return m.Text().Lookup(stackProposals[id].ask, kittui.Escape(a.Host), stackLabel(name, engine))
}
