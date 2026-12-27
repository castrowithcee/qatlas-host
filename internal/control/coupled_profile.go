package control

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// ControlProfileProposeCommand proposes a profile for one layer to coupled hosts, with StationProfileCommand, and answers
// what became of it on each. Its arguments are ProfileProposeArgs, its answer is a ProfileProposeResult. It needs the
// purpose area control. The command line refuses an agent.
const ControlProfileProposeCommand = "control.profile.propose"

// ControlProfileAssignCommand is ControlProfileProposeCommand that also sends an order to each host named in Direct, which
// runs it where that host permits it. It is a change, so that no caller who may only propose runs anything.
const ControlProfileAssignCommand = "control.profile.assign"

// ControlProfileTimeout is how long a client should wait for the command above, as RekeyTimeout.
const ControlProfileTimeout = RekeyTimeout

// ProfileProposeMaxBytes bounds the JSON of ProfileProposeArgs. The proposal to a host is smaller, so it stays below
// ProposalMaxBytes, the most a host takes.
const ProfileProposeMaxBytes = ProposalMaxBytes - 1<<10

// ProfileProposeArgs is the profile and the hosts it goes to: either Hosts, as HostEntry.Name, or Group, the empty name
// for those without one. Without Confirm no host gets the profile, each is only asked whether it takes one. It has no
// field for where the profile comes from.
type ProfileProposeArgs struct {
	Hosts   []string `json:"hosts,omitempty"`
	Group   *string  `json:"group,omitempty"`
	Layer   string   `json:"layer"`
	Profile string   `json:"profile"`
	// Reason is optional text of at most ProposalMaxReasonChars characters.
	Reason  string `json:"reason,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
	// Direct are the hosts that were shown as assigning the profile directly, for ControlProfileAssignCommand only. A host
	// that is not named here gets a proposal, also when it permits more by now.
	Direct []string `json:"direct,omitempty"`
}

// Check refuses arguments that name no hosts or do not fit into a request. It does not know the format of a profile.
func (a ProfileProposeArgs) Check() error {
	if (len(a.Hosts) > 0) == (a.Group != nil) {
		return NewError(CodeInvalid, "a profile goes either to hosts by their names or to one group")
	}
	if utf8.RuneCountInString(a.Reason) > ProposalMaxReasonChars {
		return NewError(CodeInvalid, fmt.Sprintf("the reason may hold at most %d characters", ProposalMaxReasonChars))
	}
	// Direct repeats names of Hosts and must not turn a profile that was shown as fitting into one that does not.
	a.Direct = nil
	raw, err := json.Marshal(a)
	if err != nil || len(raw) > ProfileProposeMaxBytes {
		return NewError(CodeTooLarge, fmt.Sprintf("the profile is too large to send: with the reason and the names of the hosts it may hold at most %d KiB", ProfileProposeMaxBytes>>10))
	}
	return nil
}

// The ways a profile takes to a host.
const (
	// ProfileWayDirect: the host assigns the profile from an order, without an approval.
	ProfileWayDirect = "direct"
	// ProfileWayProposal: the host gets a proposal.
	ProfileWayProposal = "proposal"
)

// ActionStationProfile is the action of a host behind an order for a profile, as the permissions of the host name it.
const ActionStationProfile = "profile.receive"

// The states of a profile on a host. With every one but ProfileHostSubmitted, ProfileHostUnclear and those of an order the
// host got neither a proposal nor an order that runs.
const (
	// ProfileHostReady: the host takes the profile. Only an answer without Confirm has it.
	ProfileHostReady = "ready"
	// ProfileHostSubmitted: the host keeps the proposal ID.
	ProfileHostSubmitted = "submitted"
	// ProfileHostRefused: the host refused, Message says why.
	ProfileHostRefused = "refused"
	// ProfileHostReadOnly: this station has the role read there.
	ProfileHostReadOnly = "read-only"
	// ProfileHostTooOld: the release of the host takes no profile, NeedsVersion is the first that does.
	ProfileHostTooOld = "too-old"
	// ProfileHostFormat: the profile has a newer format than HostFormat, the newest the host reads.
	ProfileHostFormat = "format-too-new"
	// ProfileHostNotReached: the host was not reached or gave no valid answer before anything was sent, Code says why.
	ProfileHostNotReached = "not-reached"
	// ProfileHostUnclear: the profile was sent and no valid answer came. The list of the proposals shows whether it
	// arrived; it is never sent again by itself.
	ProfileHostUnclear = "unclear"
	// ProfileHostRunning, ProfileHostDone and ProfileHostFailed are those of an order, as StationOrderRunning and its
	// neighbours; ProfileHostUnclear stands for an order that may have run as well.
	ProfileHostRunning = StationOrderRunning
	ProfileHostDone    = StationOrderDone
	ProfileHostFailed  = StationOrderFailed
)

// ProfileProposeResult is what became of the profile on each host, in the order of the list of the hosts. Format is the
// format version of the profile.
type ProfileProposeResult struct {
	Format int           `json:"format"`
	Hosts  []ProfileHost `json:"hosts"`
}

// ProfileHost is what became of a profile on one coupled host. Code is one of the commands about the proposals on a
// coupled host. Message is text for a person, that of the host is cleaned.
type ProfileHost struct {
	Name         string `json:"name"`
	Group        string `json:"group,omitempty"`
	State        string `json:"state"`
	ID           string `json:"id,omitempty"`
	Code         string `json:"code,omitempty"`
	Message      string `json:"message,omitempty"`
	NeedsVersion string `json:"needs_version,omitempty"`
	HostFormat   int    `json:"host_format,omitempty"`
	// Way is ProfileWayDirect or ProfileWayProposal for a host that takes the profile, empty otherwise.
	Way string `json:"way,omitempty"`
	// KeyFingerprint is that of the key the host holds of this station, which an administrator there names to permit it.
	KeyFingerprint string `json:"key_fingerprint,omitempty"`
	// Number is that of the order, Reason one of the OrderReason words and Run what the order did, nil while the profile is
	// not assigned. The id of the proposal of the waiting changes is Run.Proposal.
	Number string             `json:"number,omitempty"`
	Reason string             `json:"reason,omitempty"`
	Run    *StationProfileRun `json:"run,omitempty"`
}

// Ordered is h with what the host said about its order, which it bounds.
func (h ProfileHost) Ordered(r StationOrderResult) ProfileHost {
	r = r.Bounded()
	h.State, h.Reason, h.Run = r.State, r.Reason, r.Profile
	return h
}

// The outcomes of an approved proposal of a profile, for ProfileOutcome.
const (
	// ProfileOutcomeAligned: every change was made and nothing differs.
	ProfileOutcomeAligned = "aligned"
	// ProfileOutcomePartly: differences stay open.
	ProfileOutcomePartly = "partly-aligned"
	// ProfileOutcomeNone: approved, and the host told no numbers, also while the run goes on.
	ProfileOutcomeNone = "no-result"
)

// ProfileOutcome says what became of a proposal in state with the profile p, and how many differences stay open. The
// outcome is empty for a proposal of another kind and for one that was not approved.
func ProfileOutcome(state string, p *StationProfile) (outcome string, open int) {
	switch {
	case p == nil || state != ProposalApplied && state != ProposalApproving:
		return "", 0
	case p.Result == nil:
		return ProfileOutcomeNone, 0
	case p.Result.Open > 0:
		return ProfileOutcomePartly, p.Result.Open
	}
	return ProfileOutcomeAligned, 0
}
