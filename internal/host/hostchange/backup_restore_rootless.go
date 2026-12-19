package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// The restore of a stack of a rootless engine. Its files belong to numbers of the range of the user of the engine, which
// another host gives another range, so each owner is moved from the old range to the new one. Root extracts into its
// private folder and checks every number there before anything changes. The folders and volumes belong to the user of the
// engine, who could swap a folder for a link at any time, so root never writes into them: a process that is confined to
// the user namespace of the engine does (package ownermap).

// rootlessState is the state folder of the deploy service of the rootless engine of user (a test of the command surface
// holds it together with the setup of the service).
func rootlessState(user string) string { return deployStateDir + "-" + user }

// RootlessDumpDir and RootlessStageDir are the folders of the dumps of a stack, as DeployDumpDir and DeployStageDir hold
// them for the system engine.
func RootlessDumpDir(user, stack string) string {
	return path.Join(rootlessState(user), path.Base(DeployDumpDir), stack)
}

// RootlessStageDir is where the restore leaves the dumps of stack for the deploy service of the engine of user.
func RootlessStageDir(user, stack string) string {
	return path.Join(rootlessState(user), path.Base(DeployStageDir), stack)
}

// checkRootlessID refuses anything but the id of a rootless engine.
func checkRootlessID(id string) error {
	user, ok := strings.CutPrefix(id, RootlessPrefix)
	if !ok || !backuprun.ValidEngineUser(user) {
		return Argf("engine=%s does not name a rootless engine as %s<user>", id, RootlessPrefix)
	}
	return nil
}

// addEngine takes one of the parts that describe a rootless engine and refuses any other.
func (p *stackParts) addEngine(kind, value string) error {
	switch kind {
	case "engine":
		if err := checkRootlessID(value); err != nil {
			return err
		}
		p.engine, p.owner.User = value, strings.TrimPrefix(value, RootlessPrefix)
	case "stack-folder", "volume-folder":
		if err := checkRestorePath(value); err != nil {
			return err
		}
		if kind == "stack-folder" {
			p.owner.StackDir = value
		} else {
			p.owner.Volumes = value
		}
	case "user-ids", "group-ids":
		m, err := idmap.ParseArg(value)
		if err != nil {
			return Argf("%s: %v", kind, err)
		}
		if kind == "user-ids" {
			p.owner.IDs.UID = m
		} else {
			p.owner.IDs.GID = m
		}
	default:
		return Argf("%s is not one of folder=, volume=, new=, dump=, anonymous=, create=, first=, engine=, stack-folder=, volume-folder=, user-ids= and group-ids=", kind)
	}
	return nil
}

// checkEngine checks that a rootless engine is described in full, or not at all.
func (p *stackParts) checkEngine() error {
	if !p.rootless() {
		if p.owner.StackDir != "" || p.owner.Volumes != "" || p.owner.IDs.UID != nil || p.owner.IDs.GID != nil {
			return Argf("stack-folder=, volume-folder=, user-ids= and group-ids= need engine=%s<user>", RootlessPrefix)
		}
		return nil
	}
	if p.owner.StackDir == "" || p.owner.Volumes == "" {
		return Argf("a rootless engine needs stack-folder= and volume-folder=")
	}
	ids, err := ownermap.Check(p.owner.IDs)
	if err != nil {
		return Argf("the IDs of the engine %s: %v", p.engine, err)
	}
	p.owner.IDs = ids
	for _, f := range p.folders {
		if !strings.HasPrefix(f, p.owner.StackDir+"/") {
			return Argf("%s is not below the folder of the stack, %s", f, p.owner.StackDir)
		}
	}
	return nil
}

// copied says how the data is copied, for the sentence.
func (p stackParts) copied() string {
	if p.rootless() {
		return ""
	}
	return " (cp -a, under SELinux with the label of the folder)"
}

// ownersSentence says what happens to the owners of a stack of a rootless engine.
func (p stackParts) ownersSentence() string {
	if !p.rootless() {
		return ""
	}
	return fmt.Sprintf("The stack runs in the rootless engine of %s. The owners of its files are numbers of the range its engine had on the old host; "+
		"qhost reads that range, the old folder of the stack and the old user from the record of the engines in the source, and gives each owner, also in ACLs, "+
		"the number it has in the range here (user IDs %s, group IDs %s; inside:outside:count). Before the stack stops it checks every number: one outside the "+
		"old range, or one the range here has no place for, ends the restore with its name and nothing is changed. A source without the record fits only "+
		"the engine on the host it comes from. The folders are emptied and filled with the rights of the engine alone, not as root; setuid and setgid bits of "+
		"files, file capabilities, sockets and pipes are left out, and a device ends the restore. ", p.owner.User, p.owner.IDs.UID.Arg(), p.owner.IDs.GID.Arg())
}

// stackOrigin is the engine the data comes from.
type stackOrigin struct {
	RootlessEngine
	// how says what the origin is taken from.
	how string
}

// path is where the source holds the folder of the stack or of a volume that lies at dest here.
func (o stackOrigin) path(p stackParts, dest string) string {
	if rel, ok := strings.CutPrefix(dest, p.owner.StackDir+"/"); ok && slices.Contains(p.folders, dest) {
		return path.Join(o.StackDir, rel)
	}
	return path.Join(o.Volumes, strings.TrimPrefix(dest, p.owner.Volumes+"/"))
}

// planRootlessRestore plans the restore for a stack of a rootless engine. Where the source holds the data is known only
// once the record in it is read, so the commands shown before take the folders of this host.
func planRootlessRestore(src stackSource, stack string, p stackParts, want []string) Plan {
	origin := stackOrigin{RootlessEngine: p.owner}
	return Plan{
		Sentence:      stackRestoreSentence(src, stack, p),
		Commands:      rootlessCommands(src, stack, p, origin),
		NotReversible: "the data of the stack that is replaced is not kept",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := requireStackParts(ctx, stack, p, want); err != nil {
				return nil, err
			}
			files, err := src.files(ctx)
			if err != nil {
				return nil, err
			}
			if origin, err = findOrigin(ctx, src.from, stack, p, files); err != nil {
				return nil, err
			}
			paths := rootlessPaths(stack, p, origin)
			for _, x := range paths {
				if err := checkRestorePath(x); err != nil {
					return nil, err
				}
			}
			return nil, src.check(paths)
		},
		Resolve: func(context.Context) ([]Command, error) { return rootlessCommands(src, stack, p, origin), nil },
		// Runs after a failed step as well, so the data of another host never stays behind.
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			err := os.RemoveAll(unpackStage)
			if err == nil && len(p.dumps) > 0 {
				err = inEngine(ctx, p.owner.IDs, ownermap.JobClear, []string{RootlessStageDir(p.owner.User, stack)}, nil)
			}
			return nil, because("remove the private folders of the restore", err)
		},
		Notice: func() string {
			return fmt.Sprintf("the data came from the rootless engine of %s (%s); its owners were moved from the user IDs %s to %s", origin.User, origin.how,
				origin.IDs.UID.Arg(), p.owner.IDs.UID.Arg())
		},
	}
}

// rootlessPaths are the paths of the source a restore takes: the folders, the volumes and the folder of the dumps.
func rootlessPaths(stack string, p stackParts, o stackOrigin) []string {
	var out []string
	for _, d := range p.dests() {
		out = append(out, o.path(p, d))
	}
	if len(p.dumps) > 0 {
		out = append(out, RootlessDumpDir(o.User, stack))
	}
	return out
}

// rootlessCommands are the steps of restoreStackCommands with the check of all owners before the stop, and with the
// steps that write as the engine in place of those that write as root.
func rootlessCommands(src stackSource, stack string, p stackParts, o stackOrigin) []Command {
	paths := rootlessPaths(stack, p, o)
	cmds := []Command{
		{Argv: []string{"rm", "-rf", "--", unpackStage}},
		{Argv: []string{"mkdir", "-p", "-m", "0700", "--", unpackStage}},
		src.extract(paths, true),
	}
	for _, x := range paths {
		cmds = append(cmds, Command{Argv: []string{"find", unpackStage + x, "-maxdepth", "0"}})
	}
	for _, d := range p.dumps {
		cmds = append(cmds, Command{Argv: []string{"find", path.Join(unpackStage+RootlessDumpDir(o.User, stack), d.File), "-maxdepth", "0"}})
	}
	step := func(name string, moves []ownerMove) Command {
		return ownersStep{step: name, stack: stack, engine: p.engine, shift: ownermap.Shift{From: o.IDs, To: p.owner.IDs}, moves: moves}.command()
	}
	var data, dumps []ownerMove
	for _, d := range p.dests() {
		data = append(data, ownerMove{o.path(p, d), d})
	}
	if len(p.dumps) > 0 {
		dumps = []ownerMove{{RootlessDumpDir(o.User, stack), RootlessStageDir(p.owner.User, stack)}}
	}
	cmds = append(cmds, step(stepOwnersCheck, slices.Concat(data, dumps)))
	if len(dumps) > 0 {
		cmds = append(cmds, step(stepOwnersStage, dumps))
	}
	cmds = append(cmds, Command{Argv: []string{stepStackRestoreStop, stack, p.engine}, Builtin: true})
	if p.create {
		cmds = append(cmds, Command{Argv: append([]string{stepStackRestoreCreate, stack, p.engine, p.owner.Volumes}, p.volumes...), Builtin: true})
	}
	for _, m := range data {
		cmds = append(cmds, step(stepOwnersData, []ownerMove{m}))
	}
	for _, d := range p.dumps {
		cmds = append(cmds, Command{Argv: []string{stepStackDumpLoad, stack, p.engine, d.Service}, Builtin: true})
	}
	start := stepStackRestoreStart
	if p.first {
		start = stepStackRestoreFirst
	}
	cmds = append(cmds, Command{Argv: []string{start, stack, p.engine}, Builtin: true})
	if len(dumps) > 0 {
		cmds = append(cmds, step(stepOwnersClear, dumps))
	}
	return append(cmds, Command{Argv: []string{"rm", "-rf", "--", unpackStage}})
}
