package control

// ProposalUpdateVersionInput is what a submitter sends for a proposal of kind ProposalKindUpdateVersion. Variable
// may be left out for a stack with exactly one image version variable. The reason of the proposal is the Reason
// of ProposalSubmitArgs.
type ProposalUpdateVersionInput struct {
	Stack    string `json:"stack"`
	Variable string `json:"variable,omitempty"`
	Version  string `json:"version"`
}

// ProposalUpdateVersion is the normalized content of a proposal of kind ProposalKindUpdateVersion, the one the
// fingerprint covers: the variable is always named. Base is set by the service at submission, never by the
// submitter.
type ProposalUpdateVersion struct {
	Stack    string                    `json:"stack"`
	Variable string                    `json:"variable"`
	Version  string                    `json:"version"`
	Base     ProposalUpdateVersionBase `json:"base"`
}

// ProposalUpdateVersionBase is the state a proposal of kind ProposalKindUpdateVersion is bound to: the version
// the variable has and the head of the repository that holds the stack, both as of the submission. Approving
// is refused when either differs by then.
type ProposalUpdateVersionBase struct {
	Version string `json:"version"`
	Head    string `json:"head"`
}
