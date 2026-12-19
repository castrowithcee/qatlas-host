package control

// ProposalKindStackAction proposes one action on a stack that otherwise takes sudo: start, stop, restart, deploy
// or cancel. Its content is a ProposalStackAction. Approving runs the command of the same name by hand.
const ProposalKindStackAction = "stack-action"

// The actions of a ProposalStackAction, the commands 'qhost stack start', 'stop', 'restart', 'deploy' and 'cancel'.
const (
	StackActionStart   = "start"
	StackActionStop    = "stop"
	StackActionRestart = "restart"
	StackActionDeploy  = "deploy"
	StackActionCancel  = "cancel"
	// StackActionUpdate updates the stack within its update rule. Only a control station proposes it; a user of the
	// host proposes the kind update-version, so it is not one of StackActions.
	StackActionUpdate = "update"
)

// StackActions lists the actions of a ProposalStackAction.
var StackActions = []string{StackActionStart, StackActionStop, StackActionRestart, StackActionDeploy, StackActionCancel}

// ProposalStackAction is the content of a proposal of kind ProposalKindStackAction, as the submitter sends it and
// as it is stored. Reason is optional free text that says why, at most ProposalMaxReasonChars characters. It
// holds no command and no state: the approval looks at the stack as it is then.
type ProposalStackAction struct {
	Stack  string `json:"stack"`
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}
