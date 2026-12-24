package hostwatch

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// ProposeProfile proposes a profile to the host of p, at most once.
func (w *Watch) ProposeProfile(p pairings.Pairing, a control.StationProfileArgs) (control.StationProposal, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationProposal{}, err
	}
	res, err := stationquery.ProposeProfile(w.ctx, p, keys, a)
	return res, proposalError(p, err, "the profile")
}
