package stationquery

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// Handover asks the host of p question, one of control.StationHandoverQuestion that answers a StationHandover, with call
// as its arguments. The error is a *ProposalError; ReasonUnsupported is a host that does not know handovers. It sends the
// question at most once. Asking again is safe after ReasonUnclear for every question but
// control.StationHandoverOpenCommand, which would begin another handover.
func Handover(ctx context.Context, p pairings.Pairing, keys pairings.Keys, question string, call control.StationHandoverCall) (control.StationHandover, error) {
	none := control.StationHandover{}
	if !call.Valid() {
		return none, &ProposalError{Reason: ReasonRefused, Code: control.CodeInvalid}
	}
	changes := question != control.StationHandoverStatusCommand
	raw, err := askOnce(ctx, p, keys, question, call, changes)
	if err != nil {
		return none, err
	}
	if h, ok := readHandover(raw, call); ok {
		return h, nil
	}
	if changes {
		return none, &ProposalError{Reason: ReasonUnclear}
	}
	return none, &ProposalError{Reason: ReasonInvalidAnswer}
}

// readHandover decodes the answer to call; false when it is none.
func readHandover(raw json.RawMessage, call control.StationHandoverCall) (control.StationHandover, bool) {
	var in control.StationHandover
	if json.Unmarshal(raw, &in) != nil {
		return in, false
	}
	return in.Checked(call.Target())
}
