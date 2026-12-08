package control

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// CodeNotAdmin answers a peer of the host service that may reach its channel but is not an administrator per the
// group database, or no longer is.
const CodeNotAdmin = "not-admin"

// ErrNotAdmin is the answer of the host service to a peer that is neither root nor an administrator in the
// service group.
func ErrNotAdmin() *Error {
	return NewError(CodeNotAdmin, "qhost is reserved for administrators (sudo)")
}

// CodeStopping ends a stream because the service stops.
const CodeStopping = "stopping"

// The commands of the host service besides StatusCommand. The log commands read the action log and never return
// a file path or a raw line.
const (
	// HostLogListCommand lists entries of the action log, newest first, in pages.
	HostLogListCommand = "log.list"
	// HostLogVerifyCommand checks the hash chain of the action log.
	HostLogVerifyCommand = "log.verify"
	// HostRecordCommand records a finished change of the host in the action log. Only root may call it: the
	// sudo call that made the change is the proof.
	HostRecordCommand = "host.record"
	// HostLocalCommand records a finished change that a local function of the class root made without the
	// journal of host changes. Only root may call it.
	HostLocalCommand = "host.local"
	// HostCommandsSetCommand turns the switch for proposals of free commands on or off; only root may call it.
	HostCommandsSetCommand = "proposal.commands.set"
	// HostCommandsStatusCommand reads that switch.
	HostCommandsStatusCommand = "proposal.commands.status"
	// HostUsageCommand reads the current load of the host: CPU, load average, memory, swap, file systems, network and GPUs.
	HostUsageCommand = "usage"
	// HostUsageStreamCommand answers with a stream of HostUsageResult: one answer right away and one per interval
	// after it, taken from the central measurement of the service, which beats every 2 seconds, so an interval is
	// served as the next multiple of 2 seconds, until the client closes the connection, the service stops or the peer loses its access. Any
	// byte the client sends after the request ends the stream too. One stream leaves one log entry.
	HostUsageStreamCommand = "usage.stream"
)

// HostUsageResult answers HostUsageCommand. A value the host does not provide is absent.
type HostUsageResult = usage.Usage

// The intervals of HostUsageStreamCommand in seconds.
const (
	HostUsageStreamDefaultSeconds = 5
	HostUsageStreamMinSeconds     = 2
	HostUsageStreamMaxSeconds     = 60
)

// HostUsageStreamArgs are the arguments of HostUsageStreamCommand. IntervalSeconds 0 means
// HostUsageStreamDefaultSeconds.
type HostUsageStreamArgs struct {
	IntervalSeconds int `json:"interval_seconds,omitempty"`
}

// HostCommandsSetArgs are the arguments of HostCommandsSetCommand.
type HostCommandsSetArgs struct {
	Enabled bool `json:"enabled"`
}

// HostCommandsResult answers HostCommandsSetCommand and HostCommandsStatusCommand: whether proposals of the kind
// ProposalKindCommand are accepted. The switch is off until root turns it on.
type HostCommandsResult struct {
	Enabled bool `json:"enabled"`
}

// Limits of HostLogListCommand: a request without a limit gets HostLogDefaultLimit entries.
const (
	HostLogDefaultLimit = 200
	HostLogMaxLimit     = 500
)

// The results an entry records, as HostLogListArgs.Result filters them.
const (
	HostLogResultSuccess = "success"
	HostLogResultFailure = "failure"
)

// HostLogListArgs are the arguments of HostLogListCommand. Every field narrows the result; From and To are
// RFC 3339 times, both inclusive. Action is an action word such as "log.read". Limit is 1 to HostLogMaxLimit, 0
// meaning HostLogDefaultLimit. After is the Next of the previous answer.
type HostLogListArgs struct {
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Action string `json:"action,omitempty"`
	Result string `json:"result,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	After  string `json:"after,omitempty"`
}

// HostLogEntry is one entry of the action log as its parsed fields carry it. ClientUID is a pointer because 0
// is root.
type HostLogEntry struct {
	Seq        uint64         `json:"seq"`
	Time       time.Time      `json:"time"`
	ClientUID  *uint32        `json:"client_uid,omitempty"`
	Action     string         `json:"action"`
	Result     string         `json:"result"`
	ErrorCode  string         `json:"error_code,omitempty"`
	DurationMS int64          `json:"duration_ms,omitempty"`
	Change     *HostLogChange `json:"change,omitempty"`
	// Local names the local function of the class root an entry of host.local records.
	Local string `json:"local,omitempty"`
	// Station is the id of the control station behind a request of StationUser; display only.
	Station string `json:"station,omitempty"`
	// Caller is what the client claimed about itself; display only.
	Caller
}

// HostLogChange names the change of the host an entry records: the registered action and the journal entries.
type HostLogChange struct {
	ActionID  string `json:"action_id"`
	JournalID string `json:"journal_id"`
	UndoOf    string `json:"undo_of,omitempty"`
	// ProposalID is set for the run of a proposal of free commands.
	ProposalID string `json:"proposal_id,omitempty"`
}

// HostLogListResult answers HostLogListCommand. Next is set when more entries match; passing it as After
// continues right behind the last entry returned.
type HostLogListResult struct {
	Entries []HostLogEntry `json:"entries"`
	Next    string         `json:"next,omitempty"`
}

// HostLogVerifyMaxProblems is how many problems an answer of HostLogVerifyCommand lists at most.
const HostLogVerifyMaxProblems = 20

// HostLogDay is the state of one day file. Date is YYYY-MM-DD; Entries counts action entries. Damaged counts the
// unreadable lines of the day, such as one torn by a crash, that a marker entry right after them documents;
// such a line leaves the day intact.
type HostLogDay struct {
	Date    string `json:"date"`
	Entries int    `json:"entries"`
	Intact  bool   `json:"intact"`
	Damaged int    `json:"damaged,omitempty"`
}

// HostLogProblem is the first problem of one day: Seq is the sequence number of the entry concerned (0 for a
// line that does not parse) and Line the 1-based line number in the day's file. Code is a fixed word of the
// log, such as "chain-broken" or "unparsable-line".
type HostLogProblem struct {
	Date string `json:"date"`
	Seq  uint64 `json:"seq,omitempty"`
	Line int    `json:"line"`
	Code string `json:"code"`
}

// HostLogVerifyResult answers HostLogVerifyCommand. Intact is false when the chain is broken anywhere. Problems
// lists the first HostLogVerifyMaxProblems days with a problem, oldest first; MoreProblems says there were more.
type HostLogVerifyResult struct {
	Intact       bool             `json:"intact"`
	Days         []HostLogDay     `json:"days"`
	Problems     []HostLogProblem `json:"problems,omitempty"`
	MoreProblems bool             `json:"more_problems,omitempty"`
}

// The results of a change of the host that HostRecordCommand takes: the change stands, the change failed, and
// the change failed and the previous state is back.
const (
	HostResultApplied  = "applied"
	HostResultFailed   = "failed"
	HostResultRestored = "restored"
)

// HostRecordArgs are the arguments of HostRecordCommand. SudoUID is the human behind the sudo call, 0 when
// unknown. The arguments carry no sentence, command, argument or secret.
type HostRecordArgs struct {
	Action    string `json:"action"`
	Result    string `json:"result"`
	SudoUID   uint32 `json:"sudo_uid"`
	JournalID string `json:"journal_id"`
	UndoOf    string `json:"undo_of,omitempty"`
	// ProposalID is set for the run of a proposal of free commands.
	ProposalID string `json:"proposal_id,omitempty"`
	// Deadline is set for the take-back of a change whose deadline passed, with UndoOf naming that change. The host
	// service sends the message change-taken-back for it; TakenBack is the sentence of the change for that message
	// only and is never written to the action log.
	Deadline  bool   `json:"deadline,omitempty"`
	TakenBack string `json:"taken_back,omitempty"`
}
