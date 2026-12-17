package service

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/grants"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// imageEngine is what the check asks the container engine about the images of a stack. The engine of the size
// measurement answers it; a service without one reports the images as not checked.
type imageEngine interface {
	ImageRefs(ctx context.Context, st stacks.Stack) ([]string, error)
	ImageArch(ctx context.Context, ref string) (string, error)
}

// moveCheck answers stack.move-check. It reads the stack, its source, the grants and the names of the stored
// credentials, and changes nothing. What only the host or the client can tell is left to the client.
type moveCheck struct {
	eng    *sourceSet
	creds  *credentials.Store
	grants *grants.Store
	engine string
	images imageEngine
	log    *slog.Logger
}

func newMoveCheck(eng *sourceSet, creds *credentials.Store, g *grants.Store, engineID string, sizes *stacksize.Service, log *slog.Logger) *moveCheck {
	m := &moveCheck{eng: eng, creds: creds, grants: g, engine: cmp.Or(engineID, control.EngineSystem), log: log}
	if sizes != nil && sizes.Measurer != nil {
		m.images, _ = sizes.Measurer.Engine.(imageEngine)
	}
	return m
}

func registerMoveCheckCommand(r *control.Registry, m *moveCheck) error {
	return r.Register(control.StackMoveCheckCommand, inStack(reading(m.handle), stackField))
}

func (m *moveCheck) handle(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackMoveCheckArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if !backup.ValidStack(a.Stack) {
		return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	return m.check(ctx, a.Stack, false)
}

// moveRun is one check: the stack with its source and the result being built.
type moveRun struct {
	m   *moveCheck
	ctx context.Context
	// held says the caller holds the run slot of the stack, so the active run is its own.
	held  bool
	ref   stackRef
	owned []stackRef
	res   control.StackMoveCheckResult
}

// check is the whole check of one stack. The export asks it too, and refuses when res.CanExport is false; held says the
// caller holds the run slot of the stack.
func (m *moveCheck) check(ctx context.Context, name string, held bool) (control.StackMoveCheckResult, error) {
	owned, _, err := m.eng.ownedStacks()
	if err != nil {
		return control.StackMoveCheckResult{}, err
	}
	for _, o := range owned {
		if o.st.Name != name {
			continue
		}
		c := &moveRun{m: m, ctx: ctx, held: held, ref: o, owned: owned, res: control.StackMoveCheckResult{
			Stack: printable(name), Engine: m.engine, Blocks: []control.StackMoveIssue{}, Warnings: []control.StackMoveIssue{},
		}}
		c.blocks()
		if o.st.Err == nil {
			c.warnings()
		}
		return c.res, nil
	}
	return control.StackMoveCheckResult{}, control.NewError(control.CodeNoSuchStack, "no such stack")
}

func (c *moveRun) block(code, reason, fix, cond string, items ...string) {
	c.res.Blocks = append(c.res.Blocks, control.StackMoveIssue{Code: code, Reason: reason, Fix: fix, Condition: cond, Items: mapAll(items, printable)})
}

func (c *moveRun) warn(code, reason, fix string, items ...string) {
	if len(items) > 0 {
		c.res.Warnings = append(c.res.Warnings, control.StackMoveIssue{Code: code, Reason: reason, Fix: fix, Items: mapAll(items, printable)})
	}
}

// notChecked names a part that could not be checked; blocker says a block may hide in it.
func (c *moveRun) notChecked(what, reason string, blocker bool) {
	c.res.NotChecked = append(c.res.NotChecked, control.StackMoveUnchecked{What: what, Reason: reason, Blocker: blocker})
}

// blocks adds what stops the move.
func (c *moveRun) blocks() {
	st := c.ref.st
	if st.Err != nil {
		c.block(control.StackMoveUnreadable, "the stack cannot be read, so nothing of it can be checked",
			"Repair the stack; 'qhost stack check' names the problem.", "")
		return
	}
	if st.Folder == stacks.RootFolder {
		c.block(control.StackMoveRootStack,
			"the stack is the whole folder of its source, so it cannot join a source that exists; it can be imported as a source of its own",
			"Import it as a new source on the other host.", control.StackMoveIntoExisting)
	}
	if strings.HasPrefix(st.Dir, recipe.StackRoot+"/") {
		c.block(control.StackMoveRecipe, "the stack belongs to a recipe of qhost, which sets it up on every host itself",
			"Install the recipe on the other host instead of moving the stack.", "")
	}
	if rootlessEngine(c.m.engine) {
		c.block(control.StackMoveNotSystem, "the stack runs in a rootless engine; only stacks of the system engine move",
			"Move only stacks of the system engine.", "")
	}
	c.blockWork()
	c.blockBinds()
}

// blockWork blocks changes that are not committed and a run that is going on.
func (c *moveRun) blockWork() {
	st := c.ref.st
	changes, err := c.ref.src.eng.Changes(c.ctx)
	if err != nil {
		c.notChecked(control.StackMoveUncommitted, "the working copy could not be read", true)
	}
	var files []string
	for _, ch := range changes {
		if ch.Stack == st.Name {
			files = append(files, ch.Path)
		}
	}
	if len(files) > 0 {
		c.block(control.StackMoveUncommitted, "the stack folder has changes that are not committed, and the move takes the committed state",
			"Commit them with 'qhost source commit' or take them back with 'qhost source discard'.", "", files...)
	}
	snap, err := c.ref.src.eng.Snapshot()
	if err != nil {
		c.notChecked(control.StackMoveRunActive, "the state of the runs could not be read", true)
	} else if snap.Active[st.Name] != "" && !c.held {
		c.block(control.StackMoveRunActive, "a run of the stack is going on", "Wait for the run to end, or cancel it with 'qhost cancel <stack>'.", "")
	}
}

// blockBinds blocks data and files outside the stack folder: they stay behind, and the stack does not start
// without the files. A system path of the fixed list only warns, one warning for each service and path.
func (c *moveRun) blockBinds() {
	scan := stacks.ScanMove(c.ref.st)
	if len(scan.OutsideBinds) > 0 {
		c.block(control.StackMoveOutsideBind, "a bind mount or a volume keeps its data outside the stack folder, and what lies there does not move with the stack",
			"Move the data into the stack folder and mount it with a relative path such as ./data, in the compose file yourself.", "", scan.OutsideBinds...)
	}
	if len(scan.OutsideFiles) > 0 {
		c.block(control.StackMoveOutsideFile, "the compose files need files outside the stack folder, and the stack does not start on the other host without them",
			"Put the files into the stack folder and name them with a relative path, in the compose file yourself.", "", scan.OutsideFiles...)
	}
	for _, item := range scan.SystemBinds {
		c.warn(control.StackMoveSystemPath, "a bind mount names a system path of the host, which does not move with the stack, and the other host must have it",
			"Check that the other host has the path.", item)
	}
	c.warn(control.StackMoveAbsoluteBind, "a bind mount names a path inside the stack folder as an absolute path, which is right on the other host only if the folder has the same path there",
		"Use a relative path such as ./data in the compose file.", scan.InsideAbsBinds...)
	c.unclear("unresolved-paths", "a path depends on a variable without value: ", scan.Unresolved)
	c.unclear("included-files", "not followed, so what they bring in is not checked: ", scan.Skipped)
	c.unclear("compose-files", "not readable: ", scan.Unreadable)
}

// unclear names a part that a block may hide in and that could not be checked, with the items it is about.
func (c *moveRun) unclear(what, reason string, items []string) {
	if len(items) > 0 {
		c.notChecked(what, printable(reason+strings.Join(items, ", ")), true)
	}
}
