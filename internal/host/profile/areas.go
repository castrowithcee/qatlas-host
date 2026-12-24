package profile

import (
	"context"
	"errors"

	"go.yaml.in/yaml/v3"
)

// The differences of the block areas, each followed by the name of the area, which the interface translates.
const (
	AreaOff = "purpose area off: "
	// AreaNeedsDocker marks an area without a step.
	AreaNeedsDocker = "purpose area needs Docker first, which the recipe docker under Software > Recipes installs: "
)

// AreaNeed is what one wanted area that is off still needs.
type AreaNeed struct {
	Area string
	// NoDocker says there is no step because the deploy service needs Docker; Step is empty then.
	NoDocker bool
	Step     Step
}

// AreaPlanner returns the needs of the wanted areas. An area that is on has none, and areas that are not wanted are
// never named and never switched off: the list means at least these.
type AreaPlanner func(names []string) ([]AreaNeed, error)

// Read returns the AreaPlanner of the host.
func (areasBlock) Read(ctx context.Context, e Env) (any, error) {
	if e.Areas == nil {
		return nil, errors.New("no access to the purpose areas")
	}
	return e.Areas(ctx)
}

func areaNeeds(want *yaml.Node, have any) ([]AreaNeed, error) {
	var names []string
	plan, ok := have.(AreaPlanner)
	if !ok {
		return nil, errors.New("no access to the purpose areas")
	}
	if err := want.Decode(&names); err != nil {
		return nil, err
	}
	return plan(names)
}

// Compare names each wanted area that is off.
func (areasBlock) Compare(want *yaml.Node, have any) []string {
	needs, err := areaNeeds(want, have)
	if err != nil {
		return []string{err.Error()}
	}
	var out []string
	for _, n := range needs {
		if n.NoDocker {
			out = append(out, AreaNeedsDocker+n.Area)
		} else {
			out = append(out, AreaOff+n.Area)
		}
	}
	return out
}

// Plan switches on each area that has a step.
func (areasBlock) Plan(_ context.Context, _ Env, want *yaml.Node, have any) ([]Step, error) {
	needs, err := areaNeeds(want, have)
	if err != nil {
		return nil, err
	}
	var steps []Step
	for _, n := range needs {
		if !n.NoDocker {
			steps = append(steps, n.Step)
		}
	}
	return steps, nil
}
