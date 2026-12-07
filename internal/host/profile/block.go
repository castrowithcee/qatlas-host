package profile

import (
	"context"

	"go.yaml.in/yaml/v3"
)

// Block is the contract of a building block of a profile. Every block validates its entry from the text alone.
// A block that also implements Planner can be applied; one that does not is reported as not supported yet, so a
// profile may name blocks of areas that arrive later and still be checked today.
type Block interface {
	// Name is the key of the entry in the profile.
	Name() string
	// Validate returns what does not fit in the entry, one short text per problem and none with a value.
	Validate(n *yaml.Node, o Options) []string
}

// Step is one change of a plan: the ID of an action of the hostchange register and its arguments.
type Step struct {
	Action string
	Args   []string
}

// Planner is the part of the contract that reads the host and plans: Read returns the actual state of what the
// block governs, Compare names where it differs from the wanted entry, and Plan turns those differences into
// steps of registered actions. Read needs no root where the host allows it; nothing here changes the host.
type Planner interface {
	Block
	Read(ctx context.Context) (any, error)
	Compare(want *yaml.Node, have any) []string
	Plan(want *yaml.Node, differences []string) ([]Step, error)
}

// blocks lists the building blocks, in the order of the template. None implements Planner yet: reading the host
// without root and the actions that apply them are still missing for each.
var blocks = []Block{adminBlock{}, sshBlock{}, firewallBlock{}, updatesBlock{}, recipesBlock{}, areasBlock{}}

// BlockNames returns the names of the building blocks of the current format.
func BlockNames() []string {
	names := make([]string, len(blocks))
	for i, b := range blocks {
		names[i] = b.Name()
	}
	return names
}

func supported(b Block) bool {
	_, ok := b.(Planner)
	return ok
}
