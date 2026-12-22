package hostrestore

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// KindStack is the kind of an entry of the stacks step.
const KindStack = "stack"

// StackHere is a stack that a deploy service of this server has. Waits says that it is stopped or was never deployed,
// so no data of this server is lost when it is restored.
type StackHere struct {
	Engine, Name string
	Waits        bool
}

// Stacks are the entries of the stacks step: the stacks of this server, of which only the waiting ones are chosen, and
// those of the old server that none of its deploy services has. open names the services that could not be asked.
func Stacks(old hostdescription.Description, here []StackHere, open []string) []Entry {
	var list []hostchange.RestoreCheck
	for _, s := range here {
		c := hostchange.RestoreCheck{ID: hostchange.RestoreStackID(s.Engine, s.Name), Name: s.Name, Kind: KindStack, Off: !s.Waits,
			Notes: []string{"is stopped here; its data comes from the snapshot, then it starts"}}
		if c.Off {
			c.Notes = []string{"runs here already: restoring it REPLACES its data"}
		}
		list = append(list, c)
	}
	for _, s := range old.Needs.Stacks {
		id := hostchange.RestoreStackID(s.Engine, s.Stack)
		if !slices.ContainsFunc(list, func(c hostchange.RestoreCheck) bool { return c.ID == id }) {
			list = append(list, hostchange.RestoreCheck{ID: id, Name: backupcompare.Mask(s.Stack), Kind: KindStack,
				Problem: "no deploy service here has it: bind its source with restore-deploy first"})
		}
	}
	for _, o := range open {
		list = append(list, hostchange.RestoreCheck{ID: "not-asked", Name: "not-asked", Kind: hostchange.ServiceGroupInfo, Problem: o})
	}
	return Checks(list)
}
