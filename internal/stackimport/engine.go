package stackimport

import (
	"errors"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// Engine is the container engine of this host a stack goes into. The zero value is the system engine.
type Engine struct {
	// User owns the rootless engine, IDs is its range and Volumes the folder of its volumes.
	User    string
	IDs     ownermap.Namespace
	Volumes string
}

// ID is the id of the engine, as --engine takes it.
func (e Engine) ID() string {
	if e.User == "" {
		return control.EngineSystem
	}
	return hostchange.RootlessPrefix + e.User
}

// EngineChoice names the engine for the archive of a stack that ran in a rootless engine or in the system engine, or
// what keeps it from being chosen.
type EngineChoice func(rootless bool) (Engine, *control.StackMoveIssue)

// Rootless tells whether the stack goes into a rootless engine.
func (p Preview) Rootless() bool { return strings.HasPrefix(p.Engine, hostchange.RootlessPrefix) }

// owners finds the engine of an import and gives every entry of the archive the numbers it has there.
type owners struct {
	choice EngineChoice
	asked  bool
	engine Engine
	// issue keeps the archive from any engine of the host; shift is nil for the system engine and after an issue.
	issue    *control.StackMoveIssue
	shift    *ownermap.Shift
	problems ownermap.Problems
}

// ask chooses the engine once the manifest is known.
func (o *owners) ask(m stackarchive.Manifest) {
	if o.asked {
		return
	}
	o.asked = true
	refuse := func(reason, fix string) {
		o.issue = &control.StackMoveIssue{Code: BlockEngine, Reason: visible(reason), Fix: fix}
	}
	rootless := strings.HasPrefix(m.Engine, hostchange.RootlessPrefix)
	if !rootless && m.Engine != control.EngineSystem {
		refuse("the archive names the engine "+m.Engine+", which qhost does not know", "Export the stack again on the old host.")
		return
	}
	if o.choice != nil {
		if o.engine, o.issue = o.choice(rootless); o.issue != nil {
			return
		}
	}
	const numbers = ", and the owners of its files cannot change from one kind of engine to the other"
	switch here := o.engine.User != ""; {
	case rootless && !here:
		refuse("the stack ran in the rootless engine "+m.Engine+" and goes only into a rootless engine, not into the system engine"+numbers,
			"Name a rootless engine of this host with --engine "+hostchange.RootlessPrefix+"<user>.")
		return
	case !rootless && here:
		refuse("the stack ran in the system engine and goes only into the system engine, not into the rootless engine "+o.engine.ID()+numbers, "Leave out --engine.")
		return
	case !rootless:
		return
	}
	var from ownermap.Namespace
	err := errors.New("it names none")
	if m.IDs != nil {
		from, err = ownermap.Check(*m.IDs)
	}
	if err != nil {
		refuse("the archive does not name a usable range of the rootless engine the stack ran in: "+err.Error(), "Export the stack again on the old host.")
		return
	}
	o.shift = &ownermap.Shift{From: from, To: o.engine.IDs}
}

// visitor is visit with the owners of this host. Only an entry whose owners all can move reaches the unpacker of visit,
// so no number of the old host is ever given to a file here; strict ends the reading at the first other one.
func (o *owners) visitor(visit Visit, strict bool) Visit {
	return func(m stackarchive.Manifest, e backuptarget.Entry, r io.Reader) error {
		o.ask(m)
		if strict && o.issue != nil {
			return errors.New(o.issue.Reason)
		}
		if o.shift != nil {
			moved, err := o.shift.Move(ownermap.Owners{UID: e.UID, GID: e.GID, ACL: e.ACL, DefaultACL: e.DefaultACL})
			o.problems.Add(err, e.Path)
			if err != nil && strict {
				return o.problems.Err()
			}
			e.UID, e.GID, e.ACL, e.DefaultACL = moved.UID, moved.GID, moved.ACL, moved.DefaultACL
		}
		return visit(m, e, r)
	}
}

// engine adds the engine and what keeps the archive out of it.
func (p *Preview) engine(o *owners) {
	if p.Owners = o.shift; o.issue != nil {
		p.Blocks = append(p.Blocks, *o.issue)
		return
	}
	p.Engine, p.volumeDir = o.engine.ID(), dockerVolumes
	if o.shift == nil {
		return
	}
	p.volumeDir = o.engine.Volumes
	if list := o.problems.List(); len(list) > 0 {
		p.block(BlockOwners, "files of the archive belong to numbers that have no place in the engine "+p.Engine+" (user IDs "+o.shift.To.UID.Arg()+", group IDs "+
			o.shift.To.GID.Arg()+"; inside:outside:count)", "Give the user of the engine a range as large as the one on the old host (user IDs "+o.shift.From.UID.Arg()+", group IDs "+
			o.shift.From.GID.Arg()+") in /etc/subuid and /etc/subgid, or give the files another owner on the old host and export the stack again.", list...)
	}
}

// ActionArgs are the arguments of the action stack.import for the preview. enable lets it set up the deploy service of
// the system engine first, which a rootless engine has nothing of.
func (p Preview) ActionArgs(enable bool) []string {
	args := []string{p.File, p.Folder, p.SHA256}
	if p.Into.Path != "" {
		args = append(args, hostchange.StackImportInto+p.Into.Path)
	}
	if p.Rootless() {
		return append(args, hostchange.StackImportEngine+p.Engine)
	}
	if enable && p.Into.Path == "" {
		args = append(args, hostchange.StackImportEnableDeploy)
	}
	return args
}
