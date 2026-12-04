package control

import "slices"

// ProposalKindSourceChanges proposes to commit or discard local changes of a bound stack folder; its content is a
// ProposalSourceChangesInput, and the stored form is a ProposalSourceChanges. The deploy service keeps these
// proposals. The reason of the submitter is the Reason of the proposal, as for every kind without a reason of its
// own, not part of the content.
const ProposalKindSourceChanges = "source-changes"

// The actions of a ProposalSourceChanges.
const (
	SourceChangesCommit  = "commit"
	SourceChangesDiscard = "discard"
)

// ProposalSourceChangesInput is what a submitter sends: the absolute path of the bound stack folder, the action
// and the files below the folder, as 'qhost source changes' lists them. It names no file content, and the
// commit message is the one 'qhost source commit' makes. It has no member for the binding, so a submitter
// cannot set one.
type ProposalSourceChangesInput struct {
	Source string   `json:"source"`
	Action string   `json:"action"`
	Files  []string `json:"files"`
}

// ProposalSourceChanges is the normalized content, the one the fingerprint covers. Files are sorted and clean.
// Head and Hashes are set by the service when the proposal is submitted: the commit the folder was at and, for
// each file, a hash of its state then (see engine.ChangeBinding), so applying can refuse a folder that changed.
// A hash is no content, but it ties the proposal to exactly the content that was there.
type ProposalSourceChanges struct {
	Source string            `json:"source"`
	Action string            `json:"action"`
	Files  []string          `json:"files"`
	Head   string            `json:"head"`
	Hashes map[string]string `json:"hashes"`
}

// SourceBinding is the state a proposal was submitted at, passed with SourceCommitCommand or SourceDiscardCommand
// to be checked again right before the change; any difference refuses with CodeProposalChanged and changes
// nothing.
type SourceBinding struct {
	Head   string            `json:"head"`
	Hashes map[string]string `json:"hashes"`
}

// Binding returns the binding of the content.
func (c ProposalSourceChanges) Binding() SourceBinding {
	return SourceBinding{Head: c.Head, Hashes: c.Hashes}
}

// Valid reports whether the content has the shape the service gives it: a known action and a hash for every
// file and for no other.
func (c ProposalSourceChanges) Valid() bool {
	if c.Action != SourceChangesCommit && c.Action != SourceChangesDiscard || len(c.Files) == 0 || len(c.Hashes) != len(c.Files) {
		return false
	}
	for _, f := range c.Files {
		if _, ok := c.Hashes[f]; !ok {
			return false
		}
	}
	return slices.IsSorted(c.Files)
}
