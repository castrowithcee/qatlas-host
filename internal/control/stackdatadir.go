package control

// ProposalKindStackDatadir proposes creating the missing data directories of a stack and deploying it. Its content
// is a ProposalStackDatadir. Approving runs 'qhost stack datadir' with --yes.
const ProposalKindStackDatadir = "stack-datadir"

// ProposalStackDatadir is the content of a proposal of kind ProposalKindStackDatadir, as it is stored: Owner is
// "UID:GID" or empty for the one the finding proposes, Mode an octal permission mode, 0750 when the submitter
// names none. The directories are not part of it: the approval creates those the finding of the stack lists then.
type ProposalStackDatadir struct {
	Stack  string `json:"stack"`
	Owner  string `json:"owner,omitempty"`
	Mode   string `json:"mode"`
	Reason string `json:"reason,omitempty"`
}

// ProposalStackDatadirInput is ProposalStackDatadir as the submitter sends it, where the mode may be left out.
type ProposalStackDatadirInput struct {
	Stack  string `json:"stack"`
	Owner  string `json:"owner,omitempty"`
	Mode   string `json:"mode,omitempty"`
	Reason string `json:"reason,omitempty"`
}
