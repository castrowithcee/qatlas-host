package control

// ProposalKindStackPromote proposes setting the image versions of a stack to those another stack runs. Its content
// is a ProposalStackPromote. Approving runs 'qhost stack promote' with --confirm, bound to the source commit the
// approval showed.
const ProposalKindStackPromote = "stack-promote"

// ProposalStackPromote is the content of a proposal of kind ProposalKindStackPromote. Stack is the target and Source
// the stack whose versions it takes over; both belong to the deploy service that stores the proposal. Reason is
// optional free text, at most ProposalMaxReasonChars characters. It holds no version and no commit: the versions
// come from the source's deployed commit at approval, and the run is bound to the commit the approval showed.
type ProposalStackPromote struct {
	Stack  string `json:"stack"`
	Source string `json:"source"`
	Reason string `json:"reason,omitempty"`
}
