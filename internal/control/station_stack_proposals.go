package control

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The questions about proposals for stacks, for a control station of StationRolePropose only. They lie apart from the
// questions about proposals of the host, which older control stations accept with the ids of the host service only. A
// station submits, withdraws and lists proposals of ProposalKindStackAction of its own at the deploy service of an
// engine, and every other proposal is one that does not exist for it.
const (
	// StationStackProposeCommand submits a proposal. Its arguments are StationStackProposeArgs, its answer a
	// StationStackProposal.
	StationStackProposeCommand = "station.stack.propose"
	// StationStackWithdrawCommand withdraws an open proposal. Its arguments are StationStackWithdrawArgs, its answer a
	// StationStackProposal.
	StationStackWithdrawCommand = "station.stack.withdraw"
	// StationStackProposalsCommand lists the proposals of the station of every deploy service. It takes no arguments and
	// answers a StationStackProposalsResult.
	StationStackProposalsCommand = "station.stack.proposals"
)

var stationStackProposalQuestions = []string{StationStackProposeCommand, StationStackWithdrawCommand, StationStackProposalsCommand}

// StationStackProposalQuestion reports whether command is a question about proposals for stacks.
func StationStackProposalQuestion(command string) bool {
	return slices.Contains(stationStackProposalQuestions, command)
}

// StationStackProposalQuestions returns the commands of StationStackProposalQuestion.
func StationStackProposalQuestions() []string { return slices.Clone(stationStackProposalQuestions) }

// StationStackActions are the actions a control station may propose: StackActionRestart, StackActionUpdate and
// StackActionDeploy.
var StationStackActions = []string{StackActionRestart, StackActionUpdate, StackActionDeploy}

// StationStackProposeArgs name the stack of the engine, one of the StationStackActions and the reason, at most
// ProposalMaxReasonChars characters. The deploy service of the engine takes the same arguments and ignores the engine.
type StationStackProposeArgs struct {
	Stack  string `json:"stack"`
	Engine string `json:"engine"`
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}

// StationStackWithdrawArgs name the proposal and the engine whose deploy service keeps it.
type StationStackWithdrawArgs struct {
	Engine string `json:"engine"`
	ID     string `json:"id"`
}

// StationStackProposal is a proposal for a stack as the control station that submitted it sees it. Decided is zero
// until an administrator of the host approved or rejected it. Message is the text of the administrator for a
// rejection and empty in every other state: why a change failed stays on the host.
type StationStackProposal struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	Stack     string    `json:"stack"`
	Engine    string    `json:"engine"`
	Action    string    `json:"action"`
	Reason    string    `json:"reason,omitempty"`
	Submitted time.Time `json:"submitted"`
	Expires   time.Time `json:"expires"`
	Decided   time.Time `json:"decided,omitzero"`
	Message   string    `json:"message,omitempty"`
}

// StationStackProposalsResult answers StationStackProposalsCommand, the newest proposal first. More says that older ones
// are left out because the answer would be too large, Unanswered that a deploy service did not answer.
type StationStackProposalsResult struct {
	Proposals  []StationStackProposal `json:"proposals"`
	More       bool                   `json:"more,omitempty"`
	Unanswered bool                   `json:"unanswered,omitempty"`
}

// StationStackListBytes bounds the proposals of one answer, so it stays below MaxResponseBytes.
const StationStackListBytes = MaxResponseBytes - 4<<10

// ValidStationStackName reports whether name has the form of a stack name a deploy service accepts.
func ValidStationStackName(name string) bool { return stationStackName.MatchString(name) }

var stationProposalID = regexp.MustCompile(`^` + regexp.QuoteMeta(DeployProposalIDPrefix) + `[0-9a-f]{16}$`)

// ValidStationProposalID reports whether id has the form of an id of a deploy service.
func ValidStationProposalID(id string) bool { return stationProposalID.MatchString(id) }

var stationProposalStates = []string{ProposalOpen, ProposalWithdrawn, ProposalRejected, ProposalApproving, ProposalApplied,
	ProposalFailed, ProposalExpired}

// maxStationMessageChars bounds the text of an administrator for a rejection.
const maxStationMessageChars = 300

// Checked returns p as the answer of the deploy service of engine with nothing but values of the form they must have;
// false when an id, state, stack or action is not one. The answer of a rootless instance comes from its user, who is
// not trusted.
func (p StationStackProposal) Checked(engine string) (StationStackProposal, bool) {
	if !ValidStationProposalID(p.ID) || !slices.Contains(stationProposalStates, p.State) || !stationStackName.MatchString(p.Stack) ||
		!slices.Contains(StationStackActions, p.Action) {
		return StationStackProposal{}, false
	}
	p.Engine, p.Reason = engine, stationText(p.Reason, ProposalMaxReasonChars)
	if p.State == ProposalRejected {
		p.Message = stationText(p.Message, maxStationMessageChars)
	} else {
		p.Message = ""
	}
	return p, true
}

// stationText is s cut to limit characters with every unprintable one replaced, in one line.
func stationText(s string, limit int) string {
	if utf8.RuneCountInString(s) > limit {
		s = string([]rune(s)[:limit])
	}
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)), " ")
}

// Checked returns r as the answer of the deploy service of engine with the proposals that pass StationStackProposal.Checked.
func (r StationStackProposalsResult) Checked(engine string) StationStackProposalsResult {
	return r.checked(func(string) (string, bool) { return engine, true })
}

// CheckedHost is Checked for the answer of a host, which names the engine of each proposal itself: a proposal whose engine
// is none of ValidStationEngine is left out, and so is one that an engine lists twice.
func (r StationStackProposalsResult) CheckedHost() StationStackProposalsResult {
	return r.checked(func(engine string) (string, bool) { return engine, ValidStationEngine(engine) })
}

func (r StationStackProposalsResult) checked(engineOf func(string) (string, bool)) StationStackProposalsResult {
	out := StationStackProposalsResult{Proposals: []StationStackProposal{}, More: r.More, Unanswered: r.Unanswered}
	seen := map[[2]string]bool{}
	for _, p := range r.Proposals {
		engine, ok := engineOf(p.Engine)
		if !ok || seen[[2]string{engine, p.ID}] {
			continue
		}
		if p, ok := p.Checked(engine); ok {
			seen[[2]string{engine, p.ID}] = true
			out.Proposals = append(out.Proposals, p)
		}
	}
	return out.Bounded()
}

// Join adds the proposals of other to r.
func (r StationStackProposalsResult) Join(other StationStackProposalsResult) StationStackProposalsResult {
	return StationStackProposalsResult{Proposals: append(slices.Clip(r.Proposals), other.Proposals...), More: r.More || other.More,
		Unanswered: r.Unanswered || other.Unanswered}.Bounded()
}

// Bounded orders the proposals, the newest first, and leaves out those that do not fit into StationStackListBytes.
func (r StationStackProposalsResult) Bounded() StationStackProposalsResult {
	slices.SortStableFunc(r.Proposals, func(a, b StationStackProposal) int {
		return cmp.Or(b.Submitted.Compare(a.Submitted), strings.Compare(b.ID, a.ID), strings.Compare(a.Engine, b.Engine))
	})
	size := 0
	for i, p := range r.Proposals {
		raw, _ := json.Marshal(p)
		if size += len(raw) + 1; size > StationStackListBytes {
			r.Proposals, r.More = r.Proposals[:i], true
			break
		}
	}
	return r
}
