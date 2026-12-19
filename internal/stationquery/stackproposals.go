package stationquery

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// ProposeStack submits a proposal for a stack to the host of p as Propose does, to the deploy service of args.Engine. The
// error is a *ProposalError; ReasonUnsupported is a host that does not know the question, and then nothing was sent. It
// sends the proposal at most once.
func ProposeStack(ctx context.Context, p pairings.Pairing, keys pairings.Keys, args control.StationStackProposeArgs) (control.StationStackProposal, error) {
	raw, err := askProposals(ctx, p, keys, control.StationStackProposeCommand, args)
	if err != nil {
		return control.StationStackProposal{}, err
	}
	got, ok := readStackProposal(raw, args.Engine)
	if !ok || got.State != control.ProposalOpen || got.Stack != args.Stack || got.Action != args.Action {
		return control.StationStackProposal{}, &ProposalError{Reason: ReasonUnclear}
	}
	return got, nil
}

// WithdrawStack withdraws the open proposal id of this station at the deploy service of engine on the host of p.
func WithdrawStack(ctx context.Context, p pairings.Pairing, keys pairings.Keys, engine, id string) (control.StationStackProposal, error) {
	raw, err := askProposals(ctx, p, keys, control.StationStackWithdrawCommand, control.StationStackWithdrawArgs{Engine: engine, ID: id})
	if err != nil {
		return control.StationStackProposal{}, err
	}
	got, ok := readStackProposal(raw, engine)
	if !ok || got.ID != id || got.State != control.ProposalWithdrawn {
		return control.StationStackProposal{}, &ProposalError{Reason: ReasonUnclear}
	}
	return got, nil
}

// StackProposals lists the proposals for stacks of this station on the host of p, of every engine.
func StackProposals(ctx context.Context, p pairings.Pairing, keys pairings.Keys) (control.StationStackProposalsResult, error) {
	raw, err := askProposals(ctx, p, keys, control.StationStackProposalsCommand, nil)
	if err != nil {
		return control.StationStackProposalsResult{Proposals: []control.StationStackProposal{}}, err
	}
	var got control.StationStackProposalsResult
	if json.Unmarshal(raw, &got) != nil {
		return control.StationStackProposalsResult{Proposals: []control.StationStackProposal{}}, &ProposalError{Reason: ReasonInvalidAnswer}
	}
	res := got.CheckedHost()
	res.More = res.More || len(res.Proposals) > maxProposals
	res.Proposals = res.Proposals[:min(len(res.Proposals), maxProposals)]
	for i, one := range res.Proposals {
		res.Proposals[i] = plausibleStackProposal(one)
	}
	return res, nil
}

// readStackProposal decodes the answer to a proposal or a withdrawal for engine; false when it is none.
func readStackProposal(raw json.RawMessage, engine string) (control.StationStackProposal, bool) {
	var in control.StationStackProposal
	if json.Unmarshal(raw, &in) != nil {
		return in, false
	}
	out, ok := in.Checked(engine)
	return plausibleStackProposal(out), ok
}

// plausibleStackProposal returns p with the times in UTC and those that are not plausible dropped.
func plausibleStackProposal(p control.StationStackProposal) control.StationStackProposal {
	p.Submitted, p.Expires, p.Decided = plausibleTime(p.Submitted), plausibleTime(p.Expires), plausibleTime(p.Decided)
	return p
}
