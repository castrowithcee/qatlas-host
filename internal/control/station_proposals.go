package control

import (
	"slices"
	"time"
)

// The questions about proposals, for a control station of StationRolePropose only. A station submits, withdraws and
// lists proposals of ProposalKindHostChange, with StationDeviceCommand those of ProposalKindStationDevice and with
// StationProfileCommand those of ProposalKindStationProfile, its own only; every other proposal is one that does not exist for it.
const (
	// StationProposeCommand submits a proposal. Its arguments are StationProposeArgs, its answer a StationProposal.
	StationProposeCommand = "station.propose"
	// StationWithdrawCommand withdraws an open proposal. Its arguments are ProposalIDArgs, its answer a StationProposal.
	StationWithdrawCommand = "station.withdraw"
	// StationProposalsCommand lists the proposals of the station. It takes no arguments and answers a
	// StationProposalsResult.
	StationProposalsCommand = "station.proposals"
)

var stationProposalQuestions = []string{StationProposeCommand, StationWithdrawCommand, StationProposalsCommand, StationDeviceCommand,
	StationProfileCommand}

// StationProposalQuestion reports whether command is a question about proposals.
func StationProposalQuestion(command string) bool {
	return slices.Contains(stationProposalQuestions, command)
}

// StationProposalQuestions returns the commands of StationProposalQuestion.
func StationProposalQuestions() []string { return slices.Clone(stationProposalQuestions) }

// StationMaxRequest bounds one request of a control station of role. Only the role propose sends more than a word or a
// key: a proposal of at most ProposalMaxBytes, with room for the frame around it.
func StationMaxRequest(role string) int {
	const frame = 1 << 10
	if role == StationRolePropose {
		return ProposalMaxBytes + frame
	}
	return frame
}

// StationProposeArgs is the change of a proposal of ProposalKindHostChange, with the fields of ProposalHostChange, and
// the reason, at most ProposalMaxReasonChars characters. It has no field for a kind, a command or a password.
type StationProposeArgs struct {
	Action string   `json:"action"`
	Args   []string `json:"args,omitempty"`
	Keys   []string `json:"keys,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// StationProposal is a proposal as the control station that submitted it sees it. Decided is zero until an
// administrator of the host approved or rejected it. Message is the text of the administrator for a rejection and
// empty in every other state: why a change failed stays on the host.
type StationProposal struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	Action    string    `json:"action"`
	Args      []string  `json:"args"`
	Reason    string    `json:"reason,omitempty"`
	Submitted time.Time `json:"submitted"`
	Expires   time.Time `json:"expires"`
	Decided   time.Time `json:"decided,omitzero"`
	Message   string    `json:"message,omitempty"`
	// Device is set for a proposal of ProposalKindStationDevice, whose Args are only the name and the role.
	Device *StationDevice `json:"device,omitempty"`
	// Profile is set for a proposal of ProposalKindStationProfile, whose Args are only the layer.
	Profile *StationProfile `json:"profile,omitempty"`
}

// StationProposalsResult answers StationProposalsCommand, the newest proposal first. More says that older ones are left
// out because the answer would be too large.
type StationProposalsResult struct {
	Proposals []StationProposal `json:"proposals"`
	More      bool              `json:"more,omitempty"`
	// Devices says that the host takes StationDeviceCommand. A host of an earlier release leaves it out, so a station
	// knows before it sends one; that host needs a token for another device.
	Devices bool `json:"devices,omitempty"`
	// ProfileFormat is the newest profile format version the host reads. It says that the host takes
	// StationProfileCommand; a host of an earlier release leaves it out.
	ProfileFormat int `json:"profile_format,omitempty"`
}
