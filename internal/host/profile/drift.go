package profile

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// StatusNeedsRoot means the state of the host can be read only as root, and the comparison ran without it.
const StatusNeedsRoot Status = "needs-root"

// RootReader is a Block whose Read needs root. The host service never compares such a block; a person does with sudo.
type RootReader interface {
	Block
	ReadsAsRoot()
}

// Drift is the comparison of one building block of the wanted state with the host. Steps are the registered actions
// that bring the host to it; none on a block that differs means qhost only shows it, such as a setup someone else leads.
type Drift struct {
	Block   string
	Layer   Layer
	Status  Status
	Message string
	Steps   []Step
}

// CompareWanted compares the wanted state with the host, in the order of the template. Without assigned profiles there
// is nothing to compare and the host is not read. It changes nothing.
func CompareWanted(ctx context.Context, eff Effective, e Env) []Drift {
	return compareWanted(ctx, eff, e, blocks)
}

func compareWanted(ctx context.Context, eff Effective, e Env, known []Block) []Drift {
	for _, s := range eff.Blocks {
		var entry yaml.Node
		if s.Block == (sshBlock{}).Name() && entry.Encode(s.Value) == nil {
			e.ssh, _ = wantedSSH(&entry)
		}
	}
	out := make([]Drift, 0, len(eff.Blocks))
	for _, s := range eff.Blocks {
		// Merge takes the entries of known blocks only.
		if b, ok := blockOf(s.Block, known); ok {
			d := Drift{Block: s.Block, Layer: s.Layer}
			compareBlock(ctx, e, b, s.Value, &d)
			out = append(out, d)
		}
	}
	return out
}

func compareBlock(ctx context.Context, e Env, p Block, value any, d *Drift) {
	if _, ok := p.(RootReader); ok && !e.Root {
		d.Status, d.Message = StatusNeedsRoot, "only root can read this; run 'sudo qhost profile compare'"
		return
	}
	var want yaml.Node
	err := want.Encode(value)
	var have any
	if err == nil {
		have, err = p.Read(ctx, e)
	}
	if v, ok := p.(verifier); ok && err == nil {
		err = v.readable(&want, have)
	}
	if err != nil {
		d.Status, d.Message = StatusUnread, "the state of the host could not be read: "+err.Error()
		return
	}
	diff := p.Compare(&want, have)
	if d.Status, d.Message = outcome(p, diff, &want, have); d.Status == StatusFits {
		return
	}
	if d.Steps, err = p.Plan(ctx, e, &want, have); err != nil {
		d.Steps, d.Message = nil, d.Message+"; the change cannot be planned: "+err.Error()
	}
}

// outcome is the status and the message of a comparison: "fits" or the differences, then what the block notes besides.
func outcome(p Block, diff []string, want *yaml.Node, have any) (Status, string) {
	status := StatusDiffers
	if len(diff) == 0 {
		status, diff = StatusFits, []string{string(StatusFits)}
	}
	if n, ok := p.(noter); ok {
		diff = append(diff, n.notes(want, have)...)
	}
	return status, join(diff)
}

// ErrNoBlock marks a building block that the wanted state does not hold.
var ErrNoBlock = errors.New("the wanted state of this host has no such building block")

// PlannedSteps returns the steps of the blocks that differ, only those of block when it is not empty.
func PlannedSteps(drifts []Drift, block string) ([]Step, error) {
	var steps []Step
	found := block == ""
	for _, d := range drifts {
		if block == "" || d.Block == block {
			steps, found = append(steps, d.Steps...), true
		}
	}
	if !found {
		return nil, ErrNoBlock
	}
	return steps, nil
}

// byHand are the differences without a step that a block with steps can still hold.
var byHand = []string{RecipeByHand, SSHStaysHardened, SSHPortByHand, FirewallByHand, FirewallExtraByHand, FirewallSSHShut}

// Unplanned returns the differences that no step fixes and the notes of the block.
func (d Drift) Unplanned() (open, notes []string) {
	if len(d.Steps) == 0 && (d.Status == StatusDiffers || d.Status == StatusUnread) {
		return []string{d.Message}, nil
	}
	begins := func(part string) func(string) bool { return func(p string) bool { return strings.HasPrefix(part, p) } }
	for _, part := range strings.Split(d.Message, "; ") {
		switch {
		case slices.ContainsFunc(byHand, begins(part)):
			open = append(open, part)
		case slices.ContainsFunc(FirewallNotes, begins(part)):
			notes = append(notes, part)
		}
	}
	return open, notes
}
