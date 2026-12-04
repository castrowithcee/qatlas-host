package control

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// ProposalKindRollback proposes to set a stack back to the image versions before an update run; its content is
// a ProposalRollback. It has no member for the data choice: whether the data is kept or restored is chosen
// only by the person who approves, and is never stored on the proposal.
const ProposalKindRollback = "rollback"

// ProposalRollbackInput is what a submitter sends for a proposal of kind ProposalKindRollback. The reason of the
// proposal is the Reason of ProposalSubmitArgs.
type ProposalRollbackInput struct {
	Stack string `json:"stack"`
	Run   string `json:"run"`
}

// ProposalRollback is the content of a proposal of kind ProposalKindRollback. Base is set by the service when the
// proposal is submitted, never by the submitter: RollbackBase of the way back then, which binds the proposal to
// the run and to the head of the stack's working copy.
type ProposalRollback struct {
	Stack string `json:"stack"`
	Run   string `json:"run"`
	Base  string `json:"base"`
}

// RollbackBase is the fingerprint of the way back a ReturnCheckResult names: the head it was checked at and the
// version steps it would set. It does not depend on the data choice.
func RollbackBase(r ReturnCheckResult) string {
	raw, _ := json.Marshal(struct {
		Label string           `json:"label"`
		Stack string           `json:"stack"`
		Run   string           `json:"run"`
		Head  string           `json:"head"`
		Steps []ReturnStepInfo `json:"steps"`
	}{"qhost/proposal-rollback/v1", r.Stack, r.Run, r.Head, r.Steps})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
