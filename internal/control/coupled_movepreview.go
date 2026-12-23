package control

import "time"

// ControlMovePreviewCommand compares, before the first proposal, what moving several stacks from one coupled host to
// another takes with what the target has. It takes ControlMovePreviewArgs, answers a ControlMovePreview and changes
// nothing. It needs the purpose area control and fails with the codes of the commands about proposals.
const ControlMovePreviewCommand = "control.handover.preview"

// ControlMovePreviewTimeout is how long a client should wait for it: a host checks each stack in turn.
const ControlMovePreviewTimeout = 8 * time.Minute

// MaxMoveStacks bounds the stacks of one preview.
const MaxMoveStacks = 30

// ControlMoveStack names a stack with its engine on the source and the one that takes it, both as in
// ControlHandoverStartArgs.
type ControlMoveStack struct {
	Stack        string `json:"stack"`
	SourceEngine string `json:"source_engine,omitempty"`
	TargetEngine string `json:"target_engine,omitempty"`
}

// ControlMovePreviewArgs name the two hosts as HostEntry.Name and the selected stacks.
type ControlMovePreviewArgs struct {
	Source string             `json:"source"`
	Target string             `json:"target"`
	Stacks []ControlMoveStack `json:"stacks"`
}

// The reasons a host cannot take part in a move.
const (
	// MoveHostReadOnly: the host gave this station the role read.
	MoveHostReadOnly = "role-read"
	// MoveHostTooOld: the release of the host is older than ControlMoveHost.NeedsVersion.
	MoveHostTooOld = "release-too-old"
	// MoveHostUnreachable: the host did not give a valid answer; ControlMoveHost.Detail says why.
	MoveHostUnreachable = "unreachable"
)

// ControlMoveHost is one side of a preview. Reason is empty for a host that can take part.
type ControlMoveHost struct {
	Host         string `json:"host"`
	Version      string `json:"version,omitempty"`
	Reason       string `json:"reason,omitempty"`
	NeedsVersion string `json:"needs_version,omitempty"`
	Detail       string `json:"detail,omitempty"`
}

// The problems of a stack of a preview, for which the source told nothing.
const (
	MoveStackUnknown  = "no-such-stack"
	MoveStackNoEngine = "no-such-engine"
	MoveStackFailed   = "not-answered"
)

// ControlMoveStackView is one selected stack. Data is what the source told, nil with a Problem or without an answer
// of the source.
type ControlMoveStackView struct {
	ControlMoveStack
	Problem string            `json:"problem,omitempty"`
	Data    *StationMoveStack `json:"data,omitempty"`
}

// Blocked reports whether the move check of the source stands against the export of the stack.
func (v ControlMoveStackView) Blocked() bool {
	if v.Data == nil {
		return false
	}
	for _, u := range v.Data.Unchecked {
		if u.Blocker {
			return true
		}
	}
	return len(v.Data.Blocks) > 0
}

// The levels of a MoveFinding, as those of the comparison of a restore. Neither stops a move.
const (
	MoveConflict = "possible-conflict"
	MoveInfo     = "info"
)

// MoveText is a text with its stable name Rule and the Values in it, so a screen can word it in another language. They
// are in the order of the text, but for the rules disk and disk-tight: the space needed, MovePlaceFolders, MovePlaceData
// or MovePlaceAll, the engine and the free space. The rule disk-free-unknown has the place and the engine.
type MoveText struct {
	Rule   string   `json:"rule"`
	Text   string   `json:"text"`
	Values []string `json:"values,omitempty"`
}

// The places of a disk rule on the target: the stack folders, the data of the engine, or both on one file system.
const (
	MovePlaceFolders = "folders"
	MovePlaceData    = "data"
	MovePlaceAll     = "all"
)

// MoveFinding is one result of the comparison. Basis says what it rests on.
type MoveFinding struct {
	MoveText
	Topic string   `json:"topic"`
	Level string   `json:"level"`
	Basis MoveText `json:"basis"`
}

// ControlMovePreview answers ControlMovePreviewCommand. Fits is what matches; Findings and Fits are
// empty unless both hosts can take part.
type ControlMovePreview struct {
	Source   ControlMoveHost        `json:"source"`
	Target   ControlMoveHost        `json:"target"`
	Stacks   []ControlMoveStackView `json:"stacks"`
	Findings []MoveFinding          `json:"findings"`
	Fits     []MoveText             `json:"fits"`
}
