package profileoffer

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// direct holds the changes that the order of a control station makes without an approval, where the host permits it
// profiles: for each building block the actions, with the check of their arguments. Everything that is missing here waits
// for an approval, so a new block or action does until somebody looked at what it does. Never here: what an administrator,
// SSH or the firewall needs, and what takes over a tool that somebody else set up.
var direct = map[string]map[string]func(args []string) error{
	"updates": {hostchange.ActionUpdatesAutoSetup: withoutRestart},
	"recipes": {hostchange.ActionRecipeInstall: func(args []string) error { return recipes.CheckDirect(args, false) }},
	"areas":   {hostchange.ActionAreaOn: withoutSetup},
}

func withoutRestart(args []string) error {
	if slices.Contains(args, hostchange.WordReboot) {
		return errors.New("updates that restart the host need an approval")
	}
	return nil
}

// withoutSetup lets an area only show: the setup of the deploy service starts a service that runs as root and keeps secrets.
func withoutSetup(args []string) error {
	if len(args) != 1 {
		return errors.New("the setup of the deploy service needs an approval")
	}
	return nil
}

// DirectActions are the actions of all changes that can run without an approval, sorted.
func DirectActions() []string {
	var ids []string
	for _, actions := range direct {
		ids = slices.AppendSeq(ids, maps.Keys(actions))
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// CheckDirect says why the change needs an approval, nil when the order of a control station may make it.
func (c Change) CheckDirect() error {
	check, ok := direct[c.Block][c.Action]
	switch {
	case !ok:
		return fmt.Errorf("%s of %s needs an approval", c.Action, c.Block)
	case c.RevertAfter != "" || c.ByPerson() || c.Port != nil:
		return fmt.Errorf("%s needs a person to confirm it", c.Action)
	}
	return check(c.Args)
}

// Split parts the changes, each in its order, into those the order of a control station may make and those that wait for an
// approval.
func (p Preview) Split() (direct, waiting []Change) {
	for _, c := range p.Changes {
		if c.CheckDirect() == nil {
			direct = append(direct, c)
		} else {
			waiting = append(waiting, c)
		}
	}
	return direct, waiting
}
