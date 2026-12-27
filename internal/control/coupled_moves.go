package control

import (
	"regexp"
	"time"
)

// The commands with which this host, as a control station, moves several stacks from one coupled host to another, one
// handover after the other. The station keeps such a move, so it goes on after a restart. All but ControlMoveListCommand
// answer a ControlMove. They need the purpose area control and pairings of StationRolePropose.
const (
	// ControlMoveStartCommand keeps a new move. It takes ControlMovePreviewArgs, checks the selection and that both hosts can
	// take part, and proposes nothing by itself.
	ControlMoveStartCommand = "control.move.start"
	// ControlMoveListCommand takes no arguments and answers a ControlMoveList.
	ControlMoveListCommand = "control.move.list"
	// ControlMoveShowCommand reads what the station knows and asks no host. Like the two below it takes ControlMoveArgs.
	ControlMoveShowCommand = "control.move.show"
	// ControlMoveContinueCommand does the next step now. With ControlMove.Background the service does it anyway; else the move
	// goes on only as long as somebody asks this again and again.
	ControlMoveContinueCommand = "control.move.continue"
	// ControlMoveCancelCommand takes the stack back whose turn it is, unless the target imports or has it already, and begins
	// no other. A stack that moved stays on the target.
	ControlMoveCancelCommand = "control.move.cancel"
)

// ControlMoveTimeout is how long a client should wait for a command above: a step can include a move check on the source.
const ControlMoveTimeout = ControlMovePreviewTimeout

// ControlMoveArgs name a move.
type ControlMoveArgs struct {
	ID string `json:"id"`
}

var moveID = regexp.MustCompile(`^mv-[0-9a-f]{16}$`)

// ValidMoveID reports whether id has the form of the id of a move.
func ValidMoveID(id string) bool { return moveID.MatchString(id) }

// The states of a ControlMove.
const (
	MoveRunning = "running"
	// MoveCancelling: nothing begins any more, and the stack whose turn it is still goes back or to its end.
	MoveCancelling = "cancelling"
	MoveOver       = "done"
)

// ControlMove is how the move of several stacks from Source to Target stands, in the order in which they move.
// Background says that the process that answered goes on by itself.
type ControlMove struct {
	ID         string                `json:"id"`
	State      string                `json:"state"`
	Source     string                `json:"source"`
	Target     string                `json:"target"`
	Started    time.Time             `json:"started"`
	Background bool                  `json:"background"`
	Stacks     []ControlMoveProgress `json:"stacks"`
}

// ControlMoveList answers ControlMoveListCommand, the newest first.
type ControlMoveList struct {
	Moves []ControlMove `json:"moves"`
}

// The steps of a stack in a move. Each happens on the side ControlMoveProgress.On, but for those without one.
const (
	// MoveStepWaiting: another stack is before it.
	MoveStepWaiting = "waiting"
	// MoveStepCheck: the source checks whether the stack can move. It repeats while something there stands against it that may
	// pass; ControlMoveProgress.Blocks names it.
	MoveStepCheck = "check"
	// MoveStepStart: the handover begins on both hosts.
	MoveStepStart = "start"
	// The three steps an administrator of the host has to approve.
	MoveStepApproveExport  = "approve-export"
	MoveStepApproveImport  = "approve-import"
	MoveStepApproveRemoval = "approve-removal"
	// The work on the hosts, and the way of the archive between them.
	MoveStepExport   = "export"
	MoveStepTransfer = "transfer"
	MoveStepImport   = "import"
	MoveStepRemoval  = "removal"
	// MoveStepBack: the handover ends, and the source starts the stack again when it ran before. ControlMoveProgress.Reason
	// says why.
	MoveStepBack = "back"
	// MoveStepOver: ControlMoveProgress.Result says what came of it.
	MoveStepOver = "over"
)

// The results of a stack in a move.
const (
	// MoveResultMoved: the stack runs on the target. ControlMoveProgress.Kept says that the source still has it, stopped.
	MoveResultMoved = "moved"
	// MoveResultStays: the stack stays on the source, and runs there again when it ran before.
	MoveResultStays = "stays"
	// MoveResultDecide: an administrator has to look where the stack runs, since the station cannot know it.
	MoveResultDecide = "decide"
	// MoveResultNotBegun: the move was cancelled before the turn of the stack.
	MoveResultNotBegun = "not-begun"
)

// The reasons of a result. ControlMoveProgress.ReasonOn is the side they are about, empty for both.
const (
	// Of MoveResultStays. MoveReasonBlocked: the move check of the source stands against the stack, see
	// ControlMoveProgress.Blocks. MoveReasonRefused: the host refused a step with ControlMoveProgress.ReasonCode.
	MoveReasonBlocked   = "blocked"
	MoveReasonRefused   = "refused"
	MoveReasonRejected  = "rejected"
	MoveReasonFailed    = "failed"
	MoveReasonExpired   = "expired"
	MoveReasonEnded     = "ended"
	MoveReasonCancelled = "cancelled"
	// MoveReasonNoAnswer: the host took a question and gave no valid answer, again and again. Also of MoveResultDecide, for a
	// host that was silent for longer than a handover lasts.
	MoveReasonNoAnswer = "no-answer"
	// MoveReasonMismatch: the hosts name different keys or archives.
	MoveReasonMismatch = "mismatch"
	// Of MoveResultDecide. MoveReasonImportBroke: an import broke off on the target.
	MoveReasonImportBroke = "import-broke-off"
	// MoveReasonForgotten: the host does not know the handover any more. Before the archive was delivered a stack goes back
	// for it as well.
	MoveReasonForgotten = "forgotten"
	// MoveReasonBoth: the stack may run on both hosts.
	MoveReasonBoth = "may-run-twice"
	// MoveReasonNotStarted: the source could not start the stack again.
	MoveReasonNotStarted = "not-started"
	// MoveReasonHeldBack: the source keeps the stack stopped, since the target could have it.
	MoveReasonHeldBack = "held-back"
	// MoveReasonOtherHandover: another handover of the stack is open on the source.
	MoveReasonOtherHandover = "other-handover"
	// MoveReasonNotCoupled: this station is not coupled with the host any more.
	MoveReasonNotCoupled = "not-coupled"
)

// ControlMoveProgress is how one stack of a move stands since Changed. Result is empty until the stack is over; a Reason
// without a Result is why it goes back. Code and Message say why the last try did not succeed, which is repeated. The
// fingerprint and the checksum are those of ControlHandover, which an administrator compares before an approval. The
// station keeps it as it is, so another field needs another format number there; Received, Broken and Todo are only of an
// answer.
type ControlMoveProgress struct {
	ControlMoveStack
	Step        string            `json:"step"`
	On          string            `json:"on,omitempty"`
	Result      string            `json:"result,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	ReasonOn    string            `json:"reason_on,omitempty"`
	ReasonCode  string            `json:"reason_code,omitempty"`
	Blocks      []string          `json:"blocks,omitempty"`
	Kept        bool              `json:"kept,omitempty"`
	Handover    string            `json:"handover,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	SHA256      string            `json:"sha256,omitempty"`
	Size        int64             `json:"size,omitempty"`
	Ports       []StationMovePort `json:"ports,omitempty"`
	Changed     time.Time         `json:"changed"`
	Code        string            `json:"code,omitempty"`
	Message     string            `json:"message,omitempty"`

	// Received is how much of the archive is on the target while the process that answers transfers it, Broken that a
	// connection broke off and the transfer goes on in a moment.
	Received int64      `json:"received,omitempty"`
	Broken   bool       `json:"broken,omitempty"`
	Todo     []MoveTodo `json:"todo,omitempty"`
}

// What is left to do by hand, outside of qhost, for a stack that moved.
const (
	// MoveTodoDNS: the DNS records that lead to the stack must name the target.
	MoveTodoDNS = "dns"
	// MoveTodoPorts: whoever reaches the stack by the address of the source and the ports Values, also through a firewall in
	// front of the hosts, must get to the target.
	MoveTodoPorts = "ports"
	// MoveTodoOldCopy: the source still has the stack, stopped, in a rootless engine, where qhost removes none.
	MoveTodoOldCopy = "old-copy"
)

// MoveTodo is one thing left to do.
type MoveTodo struct {
	Code   string   `json:"code"`
	Values []string `json:"values,omitempty"`
}
