// Package profileoffer works out what the approval of a profile that a control station proposed does to this host: the
// profile it assigns, the wanted state after it and the changes that match the host, in the order they run. Every surface
// shows the same Preview; a run is bound to it by Preview.Effect. It reads the host and changes nothing.
package profileoffer

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-kit/approval"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
)

// effectLabel separates Preview.Effect from every other hash of the same bytes.
const effectLabel = "qhost/profile-offer/v1"

// Offer is a profile as the proposal of a control station holds it.
type Offer struct {
	// Proposal is the id of the proposal, Fingerprint its fingerprint and Station the control station that made it.
	Proposal    string        `json:"proposal"`
	Fingerprint string        `json:"fingerprint"`
	Station     string        `json:"station"`
	Layer       profile.Layer `json:"layer"`
	Profile     string        `json:"profile"`
	// Order is set for the rest of a profile that an order assigned, see control.ProposalStationProfile.
	Order string `json:"order,omitempty"`
}

// Rest reports whether the layer has the profile already, so that only the changes that need an approval are left.
func (o Offer) Rest() bool { return o.Order != "" }

// ErrLayerChanged refuses the rest of a profile whose layer has another profile or another origin by now.
var ErrLayerChanged = errors.New("the layer no longer has the profile the control station assigned")

// Host is what a Preview is worked out from: the folder of the assigned profiles, the access of the building blocks to
// the host, as root, and the actions.
type Host struct {
	Dir      string
	Env      profile.Env
	Registry *hostchange.Registry
}

// Preview is what the approval of an Offer does. It encodes as JSON, so a surface without root reads it from the command.
type Preview struct {
	Offer
	// Replaces is the profile the layer has now, nil when it has none.
	Replaces *Replaced `json:"replaces,omitempty"`
	// Blocks are the wanted state of the host once the layer has the profile, compared with the host as it is.
	Blocks []Block `json:"blocks"`
	// Assign gives the layer the profile. It always runs, before every change. A rest has none, its Assign is empty.
	Assign Change `json:"assign"`
	// Changes match the host, in the order they run.
	Changes []Change `json:"changes"`
	// Open are the differences that no change fixes.
	Open []Open `json:"open"`
	// Effect is bound to the proposal, the profiles of all layers and the changes.
	Effect string `json:"effect"`
}

// Replaced is a profile that another one replaces. It was taken from the file Path of the profile source at Commit, came
// from the control station Station or, without any of them, was assigned by hand.
type Replaced struct {
	Path    string `json:"path,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Station string `json:"station,omitempty"`
	// Diff is profile.Diff to the new one, empty when the text is the same.
	Diff []string `json:"diff,omitempty"`
}

// Block is one building block of the wanted state with the layer it comes from and what the comparison says.
type Block struct {
	Name    string         `json:"block"`
	Layer   profile.Layer  `json:"layer"`
	Value   any            `json:"value"`
	Status  profile.Status `json:"status"`
	Message string         `json:"message"`
}

// Change is one change of the host with its own entry in the journal. Its profile.Step holds what a person must know or
// enter before it runs.
type Change struct {
	// Number names the change within its Preview, from 1.
	Number int           `json:"number,omitempty"`
	Block  string        `json:"block,omitempty"`
	Layer  profile.Layer `json:"layer,omitempty"`
	profile.Step
	// Access says the change can let somebody into the host or keep somebody out.
	Access   bool     `json:"access,omitempty"`
	Sentence string   `json:"sentence"`
	Commands []string `json:"commands"`
	// RevertAfter is the time after which the change is taken back unless a new login confirms it, empty for none.
	RevertAfter string `json:"revert_after,omitempty"`
	// NotReversible says why the change cannot be undone, empty when it can.
	NotReversible string `json:"not_reversible,omitempty"`
	// Plan is the plan itself, for the program that works the Preview out.
	Plan hostchange.Plan `json:"-"`
}

// Open is a difference that stays.
type Open struct {
	Block   string `json:"block"`
	Message string `json:"message"`
}

// Look works out what the approval of o does to the host h now.
func Look(ctx context.Context, h Host, o Offer) (Preview, error) {
	p := Preview{Offer: o, Blocks: []Block{}, Changes: []Change{}, Open: []Open{}}
	if err := profile.CheckForeign(o.Layer, o.Profile); err != nil {
		return p, err
	}
	layers, err := profile.ReadLayers(h.Dir)
	if err != nil {
		return p, err
	}
	if o.Rest() {
		from, _, err := profile.ReadOrigin(h.Dir, o.Layer)
		if err != nil {
			return p, err
		}
		if from.Station != o.Station || string(layers[o.Layer]) != o.Profile {
			return p, ErrLayerChanged
		}
	} else if old, ok := layers[o.Layer]; ok {
		from, _, err := profile.ReadOrigin(h.Dir, o.Layer)
		if err != nil {
			return p, err
		}
		p.Replaces = &Replaced{Path: from.Path, Commit: from.Commit, Station: from.Station, Diff: profile.Diff(old, []byte(o.Profile))}
	}
	after := maps.Clone(layers)
	after[o.Layer] = []byte(o.Profile)
	wanted, err := profile.Merge(after)
	if err != nil {
		return p, err
	}
	if !o.Rest() {
		assign := profile.Step{Action: hostchange.ActionProfileReceive, Args: []string{string(o.Layer), o.Station}}
		plan, err := h.Registry.Describe(assign.Action, assign.Args, []byte(o.Profile))
		if err != nil {
			return p, err
		}
		p.Assign = changeOf(assign, plan)
	}
	p.compare(ctx, h, wanted)
	p.Effect, err = approval.Fingerprint(effectLabel, struct {
		Proposal string
		Layers   map[profile.Layer][]byte
		Replaces *Replaced
		Changes  []Change
	}{o.Fingerprint, layers, p.Replaces, p.Changes})
	return p, err
}

// compare compares the wanted state with the host and puts the changes in their order: those without a risk for the
// access to the host first, then SSH and the firewall, and those with a deadline last.
func (p *Preview) compare(ctx context.Context, h Host, wanted profile.Effective) {
	drifts := profile.CompareWanted(ctx, wanted, h.Env)
	for i, d := range drifts {
		p.Blocks = append(p.Blocks, Block{Name: d.Block, Layer: d.Layer, Value: wanted.Blocks[i].Value, Status: d.Status, Message: d.Message})
		open, _ := d.Unplanned()
		for _, s := range d.Steps {
			plan, err := profilehost.Describe(h.Registry, s)
			if err != nil {
				open = append(open, fmt.Sprintf("the change %s cannot be planned: %v", s.Action, err))
				continue
			}
			c := changeOf(s, plan)
			c.Block, c.Layer, c.Access = d.Block, d.Layer, d.Block == "admin" || lateBlock(d.Block)
			// What needs no approval is not part of a rest: the order made it, or it did not stand.
			if p.Rest() && c.CheckDirect() == nil {
				continue
			}
			p.Changes = append(p.Changes, c)
		}
		for _, text := range open {
			p.Open = append(p.Open, Open{Block: d.Block, Message: text})
		}
	}
	slices.SortStableFunc(p.Changes, func(a, b Change) int { return a.rank() - b.rank() })
	for i := range p.Changes {
		p.Changes[i].Number = i + 1
	}
}

func changeOf(s profile.Step, plan hostchange.Plan) Change {
	c := Change{Step: s, Sentence: plan.Sentence, Commands: make([]string, len(plan.Commands)), NotReversible: plan.NotReversible, Plan: plan}
	for i, cmd := range plan.Commands {
		c.Commands[i] = cmd.Display()
	}
	if plan.RevertAfter > 0 {
		c.RevertAfter = plan.RevertAfter.String()
	}
	return c
}

func lateBlock(name string) bool { return name == "ssh" || name == "firewall" }

func (c Change) rank() int {
	switch {
	case c.RevertAfter != "":
		return 2
	case lateBlock(c.Block):
		return 1
	}
	return 0
}

// State says what becomes of a change in one approval.
type State string

const (
	// Runs means the change runs unless one before it fails.
	Runs State = "runs"
	// LeftOut means the person left the change out.
	LeftOut State = "left-out"
	// Waits means another change with a deadline runs first: until a new login confirms that one, no other change of a
	// profile may run. The change stays open.
	Waits State = "waits"
)

// States returns what becomes of each of the changes when those with the numbers without are left out.
func (p Preview) States(without []int) ([]State, error) {
	for _, n := range without {
		if n < 1 || n > len(p.Changes) {
			return nil, fmt.Errorf("there is no change %d; this approval has %d changes", n, len(p.Changes))
		}
	}
	states, deadline := make([]State, len(p.Changes)), false
	for i, c := range p.Changes {
		switch {
		case slices.Contains(without, c.Number):
			states[i] = LeftOut
		case deadline:
			// The changes with a deadline are the last ones.
			states[i] = Waits
		default:
			states[i], deadline = Runs, c.RevertAfter != ""
		}
	}
	return states, nil
}
