package hostwatch

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// ProposeStack submits the change of a stack that a names to the host of p, to the deploy service of its engine, which an
// empty one makes the system engine.
func (w *Watch) ProposeStack(p pairings.Pairing, a control.ControlProposeArgs) (control.StationStackProposal, error) {
	args, err := stackChangeOf(a)
	if err != nil {
		return control.StationStackProposal{}, err
	}
	keys, err := w.keys()
	if err != nil {
		return control.StationStackProposal{}, err
	}
	res, err := stationquery.ProposeStack(w.ctx, p, keys, args)
	return res, stackProposalError(p, err, "the proposal")
}

// WithdrawStack withdraws the proposal id of this station at the deploy service of engine on the host of p.
func (w *Watch) WithdrawStack(p pairings.Pairing, engine, id string) (control.StationStackProposal, error) {
	switch {
	case !control.ValidStationProposalID(id):
		return control.StationStackProposal{}, control.NewError(control.CodeInvalid, "this is not the id of a proposal for a stack on a coupled host")
	case !control.ValidStationEngine(engine):
		return control.StationStackProposal{}, control.NewError(control.CodeInvalid, "the engine is not valid: give system or rootless:<user>")
	}
	keys, err := w.keys()
	if err != nil {
		return control.StationStackProposal{}, err
	}
	res, err := stationquery.WithdrawStack(w.ctx, p, keys, engine, id)
	return res, stackProposalError(p, err, "the withdrawal")
}

// StackProposals lists the proposals for stacks of this station on the host of p.
func (w *Watch) StackProposals(p pairings.Pairing) (control.StationStackProposalsResult, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationStackProposalsResult{}, err
	}
	res, err := stationquery.StackProposals(w.ctx, p, keys)
	return res, stackProposalError(p, err, "the question")
}

// stackChangeOf translates a into the arguments of a proposal for a stack, which the deploy service checks again.
func stackChangeOf(a control.ControlProposeArgs) (control.StationStackProposeArgs, error) {
	out := control.StationStackProposeArgs{Stack: a.Stack, Engine: a.Engine, Action: a.StackAction, Reason: a.Reason}
	if out.Engine == "" {
		out.Engine = control.EngineSystem
	}
	switch {
	case a.Updates || a.Recipe != "" || a.RestartService != "":
		return out, control.NewError(control.CodeInvalid, "a proposal names exactly one change: the updates, a recipe, the restart of a service or an action on a stack")
	case !control.ValidStationStackName(a.Stack):
		return out, control.NewError(control.CodeInvalid, "this is not the name of a stack, such as web")
	case !slices.Contains(control.StationStackActions, a.StackAction):
		return out, control.NewError(control.CodeInvalid, fmt.Sprintf("the action on a stack is one of %v", control.StationStackActions))
	case !control.ValidStationEngine(out.Engine):
		return out, control.NewError(control.CodeInvalid, "the engine is not valid: give system or rootless:<user>")
	case utf8.RuneCountInString(a.Reason) > control.ProposalMaxReasonChars:
		return out, control.NewError(control.CodeInvalid, fmt.Sprintf("the reason may hold at most %d characters", control.ProposalMaxReasonChars))
	}
	return out, nil
}

// stackProposalError is proposalError, with the words of a host that does not know the questions about stacks.
func stackProposalError(p pairings.Pairing, err error, what string) error {
	var e *stationquery.ProposalError
	if errors.As(err, &e) && e.Reason == stationquery.ReasonUnsupported {
		return control.NewError(control.CodeCoupledUnsupported, "the version of qhost on "+stationquery.Name(p)+" takes no proposals for stacks of a control station")
	}
	return proposalError(p, err, what)
}
