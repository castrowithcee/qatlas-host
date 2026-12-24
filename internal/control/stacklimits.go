package control

import "time"

// The commands of the limits a deploy service sets for the stacks that Git brings in, and of the new stacks it holds
// back because of them. StackLimitsShowCommand changes nothing: it answers the limits, and what other limits or
// further stacks that a person is about to confirm would lead to. HeldStacksCommand lists the stacks held back and
// AdmitStacksCommand lets some or all of those of one source in once, past the limits.
const (
	StackLimitsShowCommand = "stacks.limits.show"
	StackLimitsSetCommand  = "stacks.limits.set"
	HeldStacksCommand      = "stacks.held"
	AdmitStacksCommand     = "stacks.admit"
)

const (
	// CodeStackHeld answers a mark on a stack that is held back.
	CodeStackHeld = "stack-held"
	// CodeNotHeld answers the admission of a stack that is not held back.
	CodeNotHeld = "not-held"
	// CodeHeldChanged answers the admission of all stacks when they are not the ones that were listed any more.
	CodeHeldChanged = "held-changed"
)

// The limits as HeldInfo.Limits and StackLimitOver.Limit name them.
const (
	StackLimitStacks = "max-stacks"
	StackLimitNew    = "max-new"
)

// StackLimits are the limits of one deploy service. MaxStacks counts its stacks over every source, MaxNew the new
// stacks a poll finds together with those still held back. When new stacks go over one of them, none of them starts.
type StackLimits struct {
	MaxStacks int `json:"max_stacks"`
	MaxNew    int `json:"max_new"`
}

// StackLimitsShowArgs are the arguments of StackLimitsShowCommand; all are optional. MaxStacks and MaxNew are limits
// to try, a nil one is the one set. Adding is how many further stacks a person is about to confirm.
type StackLimitsShowArgs struct {
	MaxStacks *int `json:"max_stacks,omitempty"`
	MaxNew    *int `json:"max_new,omitempty"`
	Adding    int  `json:"adding,omitempty"`
}

// StackLimitsSetArgs are the arguments of StackLimitsSetCommand. A nil limit keeps its value; one must be given.
type StackLimitsSetArgs struct {
	MaxStacks *int `json:"max_stacks,omitempty"`
	MaxNew    *int `json:"max_new,omitempty"`
}

// StackLimitsResult answers StackLimitsShowCommand and StackLimitsSetCommand with the limits asked about or set.
// Highest is the most either can be set to, Known how many stacks the service knows and Held how many it holds back.
// Starts is how many of those a run starts for at the next poll with these limits, and Left how many stay held back.
// Over names the limits that Adding goes over; the person who confirms them may do so. Defaults are the limits of a
// service that nobody set.
type StackLimitsResult struct {
	StackLimits
	Defaults StackLimits      `json:"defaults"`
	Highest  int              `json:"highest"`
	Known    int              `json:"known"`
	Held     int              `json:"held"`
	Starts   int              `json:"starts"`
	Left     int              `json:"left"`
	Over     []StackLimitOver `json:"over,omitempty"`
}

// StackLimitOver is a limit that would be passed: Count stacks where Max are allowed.
type StackLimitOver struct {
	Limit string `json:"limit"`
	Max   int    `json:"max"`
	Count int    `json:"count"`
}

// HeldInfo are the new stacks of one source that wait for a decision. ID and Since stay the same from the first one
// held back to the last. Count is their true number, Names the first of them. Limits are the limits they go over.
type HeldInfo struct {
	ID     string    `json:"id"`
	Since  time.Time `json:"since"`
	Count  int       `json:"count"`
	Names  []string  `json:"names"`
	Limits []string  `json:"limits"`
}

// HeldStacksResult answers HeldStacksCommand with one entry per source that holds stacks back.
type HeldStacksResult struct {
	Sources []HeldSource `json:"sources"`
}

// HeldSource are all stacks one source holds back as its folder has them now. Starts is how many a run starts for
// when all of them are let in. Digest stands for exactly these stacks and is what AdmitStacksArgs takes to let all
// of them in. Truncated says that Stacks, but not Count, leaves some out.
type HeldSource struct {
	Source string `json:"source"`
	Path   string `json:"path"`
	HeldInfo
	Stacks    []HeldStack `json:"stacks"`
	Truncated bool        `json:"truncated,omitempty"`
	Starts    int         `json:"starts"`
	Digest    string      `json:"digest"`
}

// HeldStack is a stack held back. Blocked is the kind of the finding that keeps it from running even when it is let
// in, such as unreadable, and empty when a run starts for it.
type HeldStack struct {
	Name    string `json:"name"`
	Folder  string `json:"folder"`
	Blocked string `json:"blocked,omitempty"`
}

// AdmitStacksArgs are the arguments of AdmitStacksCommand: the id of the source with the names of the stacks, or
// without names the Digest of the HeldSource a person confirmed.
type AdmitStacksArgs struct {
	Source string   `json:"source"`
	Stacks []string `json:"stacks,omitempty"`
	Digest string   `json:"digest,omitempty"`
}

// AdmitStacksResult answers AdmitStacksCommand: how many stacks were let in, for how many of them a run starts, and
// how many stay held back.
type AdmitStacksResult struct {
	Source   string `json:"source"`
	Admitted int    `json:"admitted"`
	Starts   int    `json:"starts"`
	Left     int    `json:"left"`
}
