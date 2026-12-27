package control

import "errors"

// ProposalOriginQhost is the origin of a proposal that the host service made by itself. Only the service sets it: no
// command takes an origin.
const ProposalOriginQhost = "qhost"

// ProposalQhostName is the SubmitterName of such a proposal. The space keeps it apart from every user of the host, also
// from the account of the service.
const ProposalQhostName = "qhost itself"

// TurnedAwayForNow says err is the refusal of a change that may pass later: the working copy is busy, a run is
// active or the stack has local changes. Any other refusal is final for the proposal.
func TurnedAwayForNow(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Code == CodeBusy || e.Code == CodeRunActive || e.Code == CodeLocalChanges
}
