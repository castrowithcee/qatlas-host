package control

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
)

// ProposalKindSourceMove proposes moving a project folder into a source; its content is a ProposalSourceMove.
const ProposalKindSourceMove = "source-move"

// ProposalSourceMoveInput is what a submitter sends for a proposal of kind ProposalKindSourceMove: the folder of
// the project and the source it moves into, as for SourceMoveArgs. The reason is the one of the proposal.
type ProposalSourceMoveInput struct {
	Path string `json:"path"`
	Into string `json:"into"`
}

// ProposalSourceMove is the content of a proposal of kind ProposalKindSourceMove. The service sets everything
// but Path and Into when the proposal is submitted, from the preview of SourceMoveCommand: Target is the new
// folder, Stack the stack the project becomes, Ports the host ports it publishes, Running the number of
// containers that are stopped for the move, and Base the binding to the state of the preview. It holds no value
// of any file of the project.
type ProposalSourceMove struct {
	Path    string `json:"path"`
	Into    string `json:"into"`
	Target  string `json:"target"`
	Stack   string `json:"stack"`
	Ports   []int  `json:"ports,omitempty"`
	Running int    `json:"running,omitempty"`
	Base    string `json:"base"`
}

// Binding is a fingerprint of what the preview says about the move: the folders, the project, the files the
// commit would take, what it leaves out, the containers that run and the published ports. Blocks and warnings
// are not part of it: a block refuses the move on its own. Two previews of the same state have the same binding.
func (r SourceMoveResult) Binding() string {
	running := slices.Clone(r.Running)
	slices.SortFunc(running, func(a, b SourceMoveRunning) int {
		if a.Container != b.Container {
			if a.Container < b.Container {
				return -1
			}
			return 1
		}
		return 0
	})
	raw, _ := json.Marshal(struct {
		Path, Into, Target, Project, NewProject, SourceKind string
		Planned, BindMounts                                 []string
		Excluded, Included                                  []SourceExcluded
		Running                                             []SourceMoveRunning
		Ports                                               []int
	}{r.Path, r.Into, r.Target, r.Project, r.NewProject, r.SourceKind, r.PlannedFiles, r.BindMounts,
		r.Excluded, r.Included, running, r.PublishedPorts})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
