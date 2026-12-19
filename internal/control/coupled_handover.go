package control

import (
	"slices"
	"time"
)

// The commands with which this host, as a control station, leads the handover of a stack between two hosts it is coupled
// to. Both sides of the handover are kept by these hosts alone: the station asks them each time, so a ControlHandoverArgs
// is all it needs to go on at any time. All but ControlHandoverStartCommand take ControlHandoverArgs, and each answers a
// ControlHandover. They need the purpose area control and pairings of StationRolePropose, and fail with the codes of the
// commands about proposals.
const (
	// ControlHandoverStartCommand begins a handover on the target and proposes the export to the source. Its arguments are
	// ControlHandoverStartArgs.
	ControlHandoverStartCommand = "control.handover.start"
	// ControlHandoverContinueCommand does the next step, if one is possible, and returns. The transfer of the archive goes on
	// in the background of the process that answers; a second call while it runs only tells how far it is.
	ControlHandoverContinueCommand = "control.handover.continue"
	// ControlHandoverShowCommand only reads how the handover stands.
	ControlHandoverShowCommand = "control.handover.show"
	// ControlHandoverCancelCommand ends the handover, the target first. The source starts the stack again when it ran. It is
	// left alone when the target may have the stack.
	ControlHandoverCancelCommand = "control.handover.cancel"
)

// ControlHandoverTimeout is how long a client should wait for a command above: a step asks both hosts a few times.
const ControlHandoverTimeout = 4 * time.Minute

// ControlHandoverStartArgs name the stack, the two hosts as HostEntry.Name and their engines. An empty SourceEngine is
// EngineSystem, an empty TargetEngine the one of the source. A handover never changes the kind of the engine.
type ControlHandoverStartArgs struct {
	Stack        string `json:"stack"`
	Source       string `json:"source"`
	SourceEngine string `json:"source_engine,omitempty"`
	Target       string `json:"target"`
	TargetEngine string `json:"target_engine,omitempty"`
}

// ControlHandoverArgs name a handover with its two hosts and their engines, as ControlHandoverStartArgs do.
type ControlHandoverArgs struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	SourceEngine string `json:"source_engine,omitempty"`
	Target       string `json:"target"`
	TargetEngine string `json:"target_engine,omitempty"`
}

// HandoverUnknownToHost is the state of a side whose host says it has no such handover. It also says so while the deploy
// service of a rootless engine does not answer.
const HandoverUnknownToHost = "not-found"

// ControlHandoverSide is one side of a handover. State is one of HandoverStates or HandoverUnknownToHost; it is empty when
// the host gave no answer, and then Code and Message say why.
type ControlHandoverSide struct {
	Host    string `json:"host"`
	Engine  string `json:"engine"`
	State   string `json:"state,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// What a ControlHandover needs next; On names the side it happens on.
const (
	// HandoverNextApprove: an administrator of the host On decides on the proposal, whose kind the state of that side tells.
	HandoverNextApprove = "approve"
	// HandoverNextWait: the host On works, or the transfer runs.
	HandoverNextWait = "wait"
	// These are done by ControlHandoverContinueCommand. HandoverNextEnd ends the side On, since the handover failed, was
	// rejected or expired on the other one.
	HandoverNextTransfer      = "transfer"
	HandoverNextProposeImport = "propose-import"
	HandoverNextProposeRemove = "propose-removal"
	HandoverNextEnd           = "end"
	// HandoverNextRetry: a host did not answer, so nothing is done.
	HandoverNextRetry = "retry"
	// HandoverNextCancel: the handover cannot go on, only ControlHandoverCancelCommand helps.
	HandoverNextCancel = "cancel"
	// HandoverNextDecide: an administrator of the host On has to look where the stack runs.
	HandoverNextDecide = "decide"
	// HandoverNextDone: the handover is over, see ControlHandover.Moved.
	HandoverNextDone = "done"
)

// ControlHandover is how a handover stands. Fingerprint is HandoverFingerprint of the key and SHA256 the checksum of the
// encrypted archive, which an administrator compares on both hosts. Received of Size bytes are on the target. Expires is
// when the earlier side ends by itself. Code and Message say why the last step or the transfer did not succeed, and Reason
// in words why Next is what it is. It never holds the receipt.
type ControlHandover struct {
	ID          string              `json:"id"`
	Source      ControlHandoverSide `json:"source"`
	Target      ControlHandoverSide `json:"target"`
	Next        string              `json:"next"`
	On          string              `json:"on,omitempty"`
	Reason      string              `json:"reason,omitempty"`
	Fingerprint string              `json:"fingerprint,omitempty"`
	SHA256      string              `json:"sha256,omitempty"`
	Size        int64               `json:"size,omitempty"`
	Received    int64               `json:"received,omitempty"`
	Expires     *time.Time          `json:"expires,omitempty"`
	// Transferring says the transfer runs in the process that answers, Waiting that it broke off and goes on after a while.
	Transferring bool   `json:"transferring,omitempty"`
	Waiting      bool   `json:"waiting,omitempty"`
	Code         string `json:"code,omitempty"`
	Message      string `json:"message,omitempty"`
}

// Moved reports whether the stack runs on the target and was removed from the source or stays there, stopped.
func (h ControlHandover) Moved() bool {
	return h.Source.State == HandoverRemoved || h.Source.State == HandoverKept
}

// HandoverOver reports whether state ended a handover without the stack on the target. On the target no import is possible
// from then on.
func HandoverOver(state string) bool {
	return slices.Contains([]string{HandoverRejected, HandoverFailed, HandoverExpired, HandoverEnded}, state)
}

// ValidHandoverSide reports whether a handover on side can have state.
func ValidHandoverSide(side, state string) bool {
	if HandoverOver(state) || state == HandoverNeedsAdmin {
		return true
	}
	target := slices.Contains([]string{HandoverOpen, HandoverComplete, HandoverImportProposed, HandoverImporting, HandoverImported}, state)
	return slices.Contains(handoverStates, state) && target == (side == HandoverTarget)
}
