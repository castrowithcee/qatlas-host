package control

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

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
// ask for this way; there is none for another action. The answer is a StationProposal, for a change of a stack a
// StationStackProposal.
type ControlProposeArgs struct {
	Host string `json:"host"`
	// Updates proposes to install all available updates.
	Updates bool `json:"updates,omitempty"`
	// Refresh proposes to load the list of packages and to install nothing.
	Refresh bool `json:"refresh,omitempty"`
	// Recipe proposes to install the software recipe of this name, with Configure to set the one that is installed.
	Recipe string `json:"recipe,omitempty"`
	// Settings are the settings of Recipe as key=value, none of them a secret.
	Settings  []string `json:"settings,omitempty"`
	Configure bool     `json:"configure,omitempty"`
	// RestartService proposes to restart one service, named by its full unit name such as nginx.service.
	RestartService string `json:"restart_service,omitempty"`
	// Stack proposes StackAction for the stack of that name, in the Docker engine Engine: EngineSystem, which an empty
	// Engine means, or "rootless:<user>". StackAction is one of StationStackActions.
	Stack       string `json:"stack,omitempty"`
	Engine      string `json:"engine,omitempty"`
	StackAction string `json:"stack_action,omitempty"`
	// Reason is optional text of at most ProposalMaxReasonChars characters.
	Reason string `json:"reason,omitempty"`
}

// ControlWithdrawArgs names the coupled host, as HostEntry.Name, and the proposal. An id of HostProposalIDPrefix goes to
// the host service of that host and is answered with a StationProposal; one of DeployProposalIDPrefix goes to the deploy
// service of Engine, which ControlProposalsResult names for each, and is answered with a StationStackProposal.
type ControlWithdrawArgs struct {
	Host   string `json:"host"`
	ID     string `json:"id"`
	Engine string `json:"engine,omitempty"`
}

// ControlProposalsArgs names the coupled host, as HostEntry.Name.
type ControlProposalsArgs struct {
	Host string `json:"host"`
}

// ControlProposalsResult answers ControlProposalsCommand: the proposals of StationProposalsResult and, from the deploy
// services of the host, those for its stacks. StacksUnavailable says the host gave no list of the latter, as one of an
// earlier release; the list of the others stands. StackMore and StackUnanswered are More and Unanswered of that list.
type ControlProposalsResult struct {
	StationProposalsResult
	StackProposals    []StationStackProposal `json:"stack_proposals"`
	StackMore         bool                   `json:"stack_more,omitempty"`
	StackUnanswered   bool                   `json:"stack_unanswered,omitempty"`
	StacksUnavailable bool                   `json:"stacks_unavailable,omitempty"`
}

// CoupledProposal is a proposal of either kind in one shape. Engine and Stack are set for a proposal for a stack, whose
// Action is "stack." and the action; Args is empty then. Profile is set for a proposal of a profile, see ProfileOutcome.
type CoupledProposal struct {
	ID        string
	State     string
	Action    string
	Args      []string
	Engine    string
	Stack     string
	Reason    string
	Submitted time.Time
	Expires   time.Time
	Decided   time.Time
	Message   string
	Profile   *StationProfile
}

// Merged lists the proposals of both kinds, the newest first.
func (r ControlProposalsResult) Merged() []CoupledProposal {
	out := make([]CoupledProposal, 0, len(r.Proposals)+len(r.StackProposals))
	for _, p := range r.Proposals {
		out = append(out, CoupledProposal{ID: p.ID, State: p.State, Action: p.Action, Args: p.Args, Reason: p.Reason, Submitted: p.Submitted,
			Expires: p.Expires, Decided: p.Decided, Message: p.Message, Profile: p.Profile})
	}
	for _, p := range r.StackProposals {
		out = append(out, CoupledProposal{ID: p.ID, State: p.State, Action: "stack." + p.Action, Engine: p.Engine, Stack: p.Stack, Reason: p.Reason,
			Submitted: p.Submitted, Expires: p.Expires, Decided: p.Decided, Message: p.Message})
	}
	slices.SortStableFunc(out, func(a, b CoupledProposal) int {
		return cmp.Or(b.Submitted.Compare(a.Submitted), strings.Compare(b.ID, a.ID))
	})
	return out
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
