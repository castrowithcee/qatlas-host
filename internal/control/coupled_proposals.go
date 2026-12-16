package control

import "time"

// The commands of the proposals this host, as a control station, has on the hosts it is coupled to. The host service
// asks the coupled host over SSH each time and keeps nothing of the answer. They need the purpose area control and a
// pairing of StationRolePropose. A failure carries one of the codes below.
const (
	// ControlProposeCommand submits a proposal to a coupled host. Its arguments are ControlProposeArgs, its answer is a
	// StationProposal. On that host nothing changes until an administrator there applies it.
	ControlProposeCommand = "control.propose"
	// ControlWithdrawCommand withdraws an open proposal of this station. Its arguments are ControlWithdrawArgs, its
	// answer is a StationProposal.
	ControlWithdrawCommand = "control.withdraw"
	// ControlProposalsCommand lists the proposals of this station on a coupled host. Its arguments are
	// ControlProposalsArgs, its answer is a StationProposalsResult.
	ControlProposalsCommand = "control.proposals"
)

// CoupledTimeout is how long a client should wait for a command above: the limit of one query of a host and a margin.
const CoupledTimeout = 30 * time.Second

// ProposalUnknown stands for a state a coupled host answers that this version does not know.
const ProposalUnknown = "unknown"

// ControlProposeArgs names the coupled host, as HostEntry.Name, and exactly one change. The fields are all a person may
// ask for this way; there is none for another action.
type ControlProposeArgs struct {
	Host string `json:"host"`
	// Updates proposes to install all available updates.
	Updates bool `json:"updates,omitempty"`
	// Recipe proposes to install the software recipe of this name, without settings.
	Recipe string `json:"recipe,omitempty"`
	// RestartService proposes to restart one service, named by its full unit name such as nginx.service.
	RestartService string `json:"restart_service,omitempty"`
	// Reason is optional text of at most ProposalMaxReasonChars characters.
	Reason string `json:"reason,omitempty"`
}

// ControlWithdrawArgs names the coupled host, as HostEntry.Name, and the proposal.
type ControlWithdrawArgs struct {
	Host string `json:"host"`
	ID   string `json:"id"`
}

// ControlProposalsArgs names the coupled host, as HostEntry.Name.
type ControlProposalsArgs struct {
	Host string `json:"host"`
}

// The codes of the commands above. With every code but CodeCoupledUnclear nothing was stored or withdrawn.
// CodeHostKeyMismatch is one of them: the coupled host presented another key than the pairing names.
const (
	// CodeControlAreaOff: the purpose area control is off on this host.
	CodeControlAreaOff = "control-area-off"
	// CodeNotCoupled: no pairing has this name.
	CodeNotCoupled = "not-coupled"
	// CodeCoupledReadOnly: the host gave this station the role read. The pairing has to be made again for another role.
	CodeCoupledReadOnly = "coupled-read-only"
	// CodeCoupledUnreachable: no connection, or the SSH handshake failed.
	CodeCoupledUnreachable = "coupled-unreachable"
	// CodeCoupledRejected: the host does not accept a key of this host any more.
	CodeCoupledRejected = "coupled-rejected"
	// CodeCoupledTimeout: the host did not answer in time; a proposal or a withdrawal was not sent yet.
	CodeCoupledTimeout = "coupled-timeout"
	// CodeCoupledInvalid: the host answered the list with something that is no valid answer.
	CodeCoupledInvalid = "coupled-invalid-answer"
	// CodeCoupledUnsupported: the version of qhost on the host does not know the question.
	CodeCoupledUnsupported = "coupled-unsupported"
	// CodeCoupledRefused: the host refused; the message holds its cleaned text and its code.
	CodeCoupledRefused = "coupled-refused"
	// CodeCoupledUnclear: a proposal or a withdrawal was sent and no valid answer came. The host may have it; the list
	// shows it. It is never sent again by itself.
	CodeCoupledUnclear = "coupled-unclear"
)
