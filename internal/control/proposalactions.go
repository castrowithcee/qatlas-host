package control

// The kinds that propose one command of an existing service that otherwise takes sudo: a backup of a stack, a
// test message through a channel and the removal of the own maintenance window. Each content names only what
// the command takes; the reason of the proposal is the Reason of ProposalSubmitArgs. Approving runs the command
// of the same name by hand.
const (
	// ProposalKindStackBackup proposes BackupCreateCommand for one stack; its content is a ProposalStackBackup.
	ProposalKindStackBackup = "stack-backup"
	// ProposalKindNotifyTest proposes NotifyTestCommand for a channel of a deploy service; its content is a
	// ProposalNotifyTest.
	ProposalKindNotifyTest = "notify-test"
	// ProposalKindHostNotifyTest proposes NotifyTestCommand for a channel of the host; its content is a
	// ProposalNotifyTest. The host service keeps these proposals.
	ProposalKindHostNotifyTest = "host-notify-test"
	// ProposalKindWindowReset proposes WindowResetCommand for the deploy service that stores it; its content is a
	// ProposalWindowReset.
	ProposalKindWindowReset = "window-reset"
)

// ProposalStackBackup is the content of a proposal of kind ProposalKindStackBackup: a stack the service deploys.
type ProposalStackBackup struct {
	Stack string `json:"stack"`
}

// ProposalNotifyTest is the content of a proposal of kind ProposalKindNotifyTest or ProposalKindHostNotifyTest:
// the name of a channel that exists. It holds no message and no address.
type ProposalNotifyTest struct {
	Name string `json:"name"`
}

// ProposalWindowReset is the content of a proposal of kind ProposalKindWindowReset. It has no member.
type ProposalWindowReset struct{}
