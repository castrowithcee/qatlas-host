package hostwatch

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// ProposeDevice proposes to the host of p to give another device access, at most once.
func (w *Watch) ProposeDevice(p pairings.Pairing, a control.StationDeviceArgs) (control.StationProposal, error) {
	keys, err := w.keys()
	if err != nil {
		return control.StationProposal{}, err
	}
	res, err := stationquery.ProposeDevice(w.ctx, p, keys, a)
	var e *stationquery.ProposalError
	if errors.As(err, &e) && e.Reason == stationquery.ReasonUnsupported {
		return res, control.NewError(control.CodeCoupledUnsupported, "the version of qhost on "+stationquery.Name(p)+" takes no device from a control station")
	}
	return res, proposalError(p, err, "the proposal")
}
