package control

import "time"

// ProposalKindStackHold proposes one mark of a stack that otherwise takes sudo; its content is a
// ProposalStackHold. Approving runs the command of the same name by hand.
const ProposalKindStackHold = "stack-hold"

// The actions of a ProposalStackHold: the commands PauseCommand, UnpauseCommand, PinCommand, UnpinCommand and
// ResumeCommand.
const (
	HoldActionPause   = "pause"
	HoldActionUnpause = "unpause"
	HoldActionPin     = "pin"
	HoldActionUnpin   = "unpin"
	HoldActionResume  = "resume"
)

// HoldActions lists the actions of a ProposalStackHold.
var HoldActions = []string{HoldActionPause, HoldActionUnpause, HoldActionPin, HoldActionUnpin, HoldActionResume}

// ProposalStackHoldInput is what a submitter sends for a proposal of kind ProposalKindStackHold. Reason is
// optional free text that says why, at most ProposalMaxReasonChars characters.
type ProposalStackHoldInput struct {
	Stack  string `json:"stack"`
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}

// ProposalStackHold is the content of a proposal of kind ProposalKindStackHold. Base is set by the service when
// the proposal is submitted, never by the submitter: HoldBase of the stack then, so an approval refuses when the
// mark changed since. It holds no command.
type ProposalStackHold struct {
	Stack  string `json:"stack"`
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
	Base   string `json:"base"`
}

// holdOff is the HoldBase of a mark that is not set.
const holdOff = "off"

// HoldBase is the state of the mark that action changes, as a text: when it was set, or "off". For
// HoldActionResume it names the pause of a failed rollback and the halt of the automatic repair.
func HoldBase(action string, st StackStatus) string {
	since := func(h *HoldInfo) string {
		if h == nil {
			return holdOff
		}
		return h.Since.UTC().Format(time.RFC3339Nano)
	}
	switch action {
	case HoldActionPause, HoldActionUnpause:
		return since(st.OperatorPause)
	case HoldActionPin, HoldActionUnpin:
		return since(st.Pinned)
	}
	halted := holdOff
	if st.Repair != nil {
		halted = since(st.Repair.Halted)
	}
	if st.Paused == nil && halted == holdOff {
		return holdOff
	}
	pause := holdOff
	if p := st.Paused; p != nil {
		pause = p.Since.UTC().Format(time.RFC3339Nano) + " " + p.Run
	}
	return pause + " | " + halted
}

// HoldEffective says the action changes something when the mark is in the state base names; pausing a paused
// stack or resuming one that is not paused changes nothing.
func HoldEffective(action, base string) bool {
	if action == HoldActionPause || action == HoldActionPin {
		return base == holdOff
	}
	return base != holdOff
}
