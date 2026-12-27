package stationquery

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// maxProfileFormat bounds the format version a host may claim.
const maxProfileFormat = 1000

// ProposeProfile proposes a profile to the host of p, as Propose submits a proposal: at most once. ReasonUnsupported is a
// host of an earlier release, which kept nothing; StationProposalsResult.ProfileFormat tells before.
func ProposeProfile(ctx context.Context, p pairings.Pairing, keys pairings.Keys, args control.StationProfileArgs) (control.StationProposal, error) {
	raw, err := askProposals(ctx, p, keys, control.StationProfileCommand, args)
	if err != nil {
		return control.StationProposal{}, err
	}
	got, ok := readProposal(raw)
	if !ok || got.State != control.ProposalOpen || got.Profile == nil || got.Profile.Layer != args.Layer {
		return control.StationProposal{}, &ProposalError{Reason: ReasonUnclear}
	}
	return got, nil
}
