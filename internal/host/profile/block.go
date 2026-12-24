package profile

import (
	"context"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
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
	// Keys are the public keys the action takes as its input. Password says a person enters a password when the step
	// runs; it is never part of a step, a difference or anything stored.
	Keys     []string
	Password bool
}

// ByPerson says the step takes an input that only a person gives.
func (s Step) ByPerson() bool { return s.Password || len(s.Keys) > 0 }

// Planner is the part of the contract that reads the host and plans: Read returns the actual state of what the
// block governs, Compare names where it differs from the wanted entry, and Plan turns the difference into steps of
// registered actions. Plan gets the state that was read, since a step can depend on it, and returns no step for a
// difference that qhost has no action for. Read needs no root where the host allows it; nothing here changes the host.
type Planner interface {
	Block
	Read(ctx context.Context, e Env) (any, error)
	Compare(want *yaml.Node, have any) []string
	Plan(ctx context.Context, e Env, want *yaml.Node, have any) ([]Step, error)
}

// verifier is a Planner that can tell, after Read, that the wanted entry cannot be compared with the host.
type verifier interface {
	readable(want *yaml.Node, have any) error
}

// Env is the access of the blocks to the host. The package profilehost builds the one of the real host; tests pass
// an invented one.
type Env struct {
	// Root says the process runs as root, so blocks that need it can be read.
	Root bool
	// Admin reads the accounts, as root, and returns what plans a wanted administrator against them.
	Admin func(ctx context.Context) (AdminPlanner, error)
	// SSH reads the settings of the SSH server, as root, and returns what plans a wanted entry against them.
	SSH func(ctx context.Context) (SSHPlanner, error)
	// Updates reads the automatic updates, without root.
	Updates func(ctx context.Context) (pkgmgr.AutoUpdates, error)
	// SetUpUpdates returns the step that sets the automatic updates up on a host in the given state, at the place of
	// the updates in the schedule.
	SetUpUpdates func(ctx context.Context, have pkgmgr.AutoUpdates) (Step, error)
	// Recipes reads what the host has of the recipes, without root, and returns what plans wanted ones against it.
	Recipes func(ctx context.Context) (RecipePlanner, error)
	// Areas reads the purpose areas, without root for the host service and the administrators in its group, and
	// returns what plans wanted ones against them.
	Areas func(ctx context.Context) (AreaPlanner, error)
}

// blocks lists the building blocks, in the order of the template, in which their steps run too: the administrator comes
// before SSH. The firewall does not implement Planner yet.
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
