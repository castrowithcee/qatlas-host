package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// importImageLimit bounds the questions about all images of one check, importOneImage those about one.
const (
	importImageLimit = 90 * time.Second
	importOneImage   = 20 * time.Second
)

// importDeployer is what an import asks of the container engine; *compose.Deployer implements it.
type importDeployer interface {
	ProjectParts(ctx context.Context, project, dir string, log compose.Logger) (compose.ProjectParts, error)
	ExistingVolumes(ctx context.Context, names []string, log compose.Logger) ([]string, error)
	PullImages(ctx context.Context, st stacks.Stack, log compose.Logger) error
	CreateServices(ctx context.Context, st stacks.Stack, services []string, log compose.Logger) error
}

// stackImport answers stack.import.check, stack.import.commit, stack.import.load and stack.import.start.
type stackImport struct {
	d       *dumpService
	moves   *moveCheck
	folders *inspectService
	engine  importDeployer
	records removalRecords
	// options and credential are those of the update check.
	options    registry.Options
	credential func(host string) (registry.Credential, error)
	// loads holds the end of the load that is going on, by stack.
	mu    sync.Mutex
	loads map[string]context.CancelFunc
}

func registerStackImportCommands(r *control.Registry, d *dumpService, repo *repoService, moves *moveCheck, cfg Config) error {
	x := &stackImport{d: d, moves: moves, folders: &inspectService{repo: repo}, records: removalRecords{cfg.StateDir},
		options: cfg.Registry, credential: registryCredentialFrom(moves.creds), loads: map[string]context.CancelFunc{}}
	x.engine, _ = cfg.Deployer.(importDeployer)
	return errors.Join(r.Register(control.StackImportCheckCommand, inStack(reading(x.handleCheck), stackField)),
		r.Register(control.StackImportCommitCommand, inStack(changing(x.handleCommit), stackField)),
		r.Register(control.StackImportLoadCommand, inStack(changing(x.handleLoad), stackField)),
		r.Register(control.StackImportStartCommand, inStack(changing(x.handleStart), stackField)))
}

func (x *stackImport) handleCheck(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackImportCheckArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := checkExportStack(a.Stack); err != nil {
		return nil, err
	}
	if err := checkDirShape(a.Folder); err != nil {
		return nil, control.NewError(control.CodeInvalid, err.Error())
	}
	if a.Into != "" && (checkDirShape(a.Into) != nil || a.Folder != filepath.Join(a.Into, a.Stack)) {
		return nil, control.NewError(control.CodeInvalid, "the folder must be the one named like the stack in the source")
	}
	c := &importCheck{stackImport: x, res: control.StackImportCheckResult{Stack: a.Stack, Architecture: "linux/" + runtime.GOARCH,
		Conflicts: []control.StackMoveIssue{}, Images: []control.StackImportImage{}}}
	if rootlessEngine(x.moves.engine) {
		c.conflict(control.StackImportNotSystem, "this deploy service runs a rootless engine, and only the system engine imports stacks", "Import the stack with the deploy service of the system engine.")
		return c.res, nil
	}
	c.names(a)
	place := c.folder
	if a.Into != "" {
		place = c.source
	}
	if err := place(ctx, a); err != nil {
		return nil, err
	}
	c.project(ctx, a)
	c.images(ctx, a.Images)
	return c.res, fitAnswer(c.res, "the stack has too many images for one answer")
}

// importCheck is one check.
type importCheck struct {
	*stackImport
	res control.StackImportCheckResult
}

func (c *importCheck) conflict(code, reason, fix string, items ...string) {
	c.res.Conflicts = append(c.res.Conflicts, control.StackMoveIssue{Code: code, Reason: printable(reason), Fix: printable(fix), Items: mapAll(items, printable)})
}

func (c *importCheck) notChecked(what, reason string, blocker bool) {
	c.res.NotChecked = append(c.res.NotChecked, control.StackMoveUnchecked{What: what, Reason: printable(reason), Blocker: blocker})
}

// names looks for the name of the stack in the sources and in what the service keeps.
func (c *importCheck) names(a control.StackImportCheckArgs) {
	if src := c.d.c.eng.resolve().owner[a.Stack]; src != nil {
		c.conflict(control.StackImportNameTaken, "this host has a stack of this name already", "Remove it with 'sudo qhost stack remove "+a.Stack+"' first, or keep one of the two on another host.", src.conf.Path)
	}
	if rec, err := c.records.load(a.Stack); err != nil || rec != nil {
		c.conflict(control.StackImportRemoving, "a stack of this name was being removed and that did not finish", "Finish it with 'sudo qhost stack remove "+a.Stack+"'.")
	}
}

// folder asks whether the folder could be bound as a source.
func (c *importCheck) folder(ctx context.Context, a control.StackImportCheckArgs) error {
	dir := a.Folder
	conf, _, err := c.d.c.eng.load()
	if err != nil {
		return err
	}
	if _, err := c.d.c.eng.newSourceConfig(conf, "", dir); err != nil {
		c.conflict(control.StackImportFolder, err.Error(), "Choose another folder.", dir)
		return nil
	}
	v, err := c.folders.decide(ctx, control.SourceInspectArgs{Path: dir})
	if v.plan != nil {
		v.plan.close()
	}
	if err == nil && v.kase == control.SourceCaseReject {
		c.conflict(control.StackImportFolder, v.reason, v.fix, dir)
	}
	return err
}

// project looks for anything the engine has of a Compose project of this name and for volumes of the same names.
func (c *importCheck) project(ctx context.Context, a control.StackImportCheckArgs) {
	if c.engine == nil {
		c.notChecked("engine", "the container engine is not available to this check", true)
		return
	}
	log := &projectLog{}
	parts, err := c.engine.ProjectParts(ctx, a.Stack, a.Folder, log)
	if err != nil {
		c.notChecked("engine", "the container engine cannot be asked: "+log.reason(err), true)
		return
	}
	var items []string
	for _, ct := range append(parts.Containers, parts.Elsewhere...) {
		items = append(items, "container "+ct.Name)
	}
	for _, v := range parts.Volumes {
		items = append(items, "volume "+v.Name)
	}
	for _, n := range parts.Networks {
		items = append(items, "network "+n.Name)
	}
	if len(items) > 0 {
		c.conflict(control.StackImportProject, "the container engine has a Compose project of this name already", "Look at it with 'docker compose ls -a' and 'docker volume ls', and remove what is no longer needed.", items...)
	}
	if len(a.Volumes) == 0 {
		return
	}
	have, err := c.engine.ExistingVolumes(ctx, a.Volumes, log)
	if err != nil {
		c.notChecked("volumes", "the volumes cannot be listed: "+log.reason(err), true)
	} else if len(have) > 0 {
		c.conflict(control.StackImportVolume, "the container engine has a volume of this name already, and an import never writes into one that is there", "Remove it with 'docker volume rm' when its data is no longer needed.", have...)
	}
}

// handleLoad answers stack.import.load.
func (x *stackImport) handleLoad(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackImportLoadArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := checkExportStack(a.Stack); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(a.Services, func(s string) bool { return !dbdump.ValidService(s) }) {
		return nil, control.NewError(control.CodeInvalid, "a service name is not valid")
	}
	if a.Cancel {
		x.mu.Lock()
		defer x.mu.Unlock()
		if end := x.loads[a.Stack]; end != nil {
			end()
		}
		return control.StackImportLoadResult{Stack: a.Stack, Loaded: []control.DumpLoadArgs{}}, nil
	}
	if x.engine == nil || x.d.load == nil {
		return nil, control.NewError(control.CodeNoDeployer, "the import of a stack is not available in this version")
	}
	ctx, cancel := context.WithTimeout(ctx, control.StackImportLoadTimeout)
	defer cancel()
	res := control.StackImportLoadResult{Stack: a.Stack, Loaded: []control.DumpLoadArgs{}}
	err := x.d.c.eng.WithStack(ctx, a.Stack, "import", func(ctx context.Context, st stacks.Stack, _ string) (err error) {
		// The run slot lets one load of the stack work at a time.
		x.setLoad(a.Stack, cancel)
		defer x.setLoad(a.Stack, nil)
		res.Loaded, err = x.load(ctx, st, a.Services)
		return err
	})
	if err != nil {
		err = x.failed(a.Stack, err)
		x.d.c.log.Warn("stack import failed", "stack", a.Stack, "error", err.Error())
		return nil, err
	}
	x.d.c.log.Info("stack import loaded", "stack", a.Stack, "dumps", len(res.Loaded))
	return res, nil
}

func (x *stackImport) setLoad(stack string, end context.CancelFunc) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if delete(x.loads, stack); end != nil {
		x.loads[stack] = end
	}
}

// load pulls the images and loads the dumps of the services. The caller holds the run slot of the stack.
func (x *stackImport) load(ctx context.Context, st stacks.Stack, services []string) ([]control.DumpLoadArgs, error) {
	loaded := []control.DumpLoadArgs{}
	if err := routedErr(x.d.c.eng, st.Name, func(e *engine.Engine) error { return e.AwaitsFirstRun(st.Name) }); err != nil {
		return loaded, err
	}
	x.d.c.secrets.register(st)
	log := &projectLog{}
	if err := x.engine.PullImages(ctx, st, log); err != nil {
		return loaded, errors.New("the images could not be pulled: " + log.reason(err))
	}
	if len(services) == 0 {
		return loaded, nil
	}
	if err := x.engine.CreateServices(ctx, st, services, log); err != nil {
		return loaded, errors.New("the containers of the databases could not be created: " + log.reason(err))
	}
	for _, service := range services {
		kind, err := x.d.loadInto(ctx, st.Name, service)
		if err != nil {
			return loaded, fmt.Errorf("the dump of %s could not be loaded: %w", service, err)
		}
		loaded = append(loaded, control.DumpLoadArgs{Stack: st.Name, Service: service, Kind: string(kind)})
	}
	return loaded, nil
}

// failed is the answer to err with the secrets of the stack removed.
func (x *stackImport) failed(stack string, err error) error {
	if errors.Is(err, engine.ErrRanBefore) {
		return control.NewError(control.CodeInvalid, "the stack is not stopped or ran before, so this is no import that waits for its first run")
	}
	var ce *control.Error
	if ans := runsAnswer(err); errors.As(ans, &ce) {
		return ce
	}
	return control.NewError(control.CodeStackAction, printable(x.d.c.freeText(control.ContainerKindOwn, stack)(err.Error())))
}

// handleStart answers stack.import.start.
func (x *stackImport) handleStart(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackActionArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := checkExportStack(a.Stack); err != nil {
		return nil, err
	}
	info, err := routed(x.d.c.eng, a.Stack, func(e *engine.Engine) (engine.RunInfo, error) { return e.FirstRun(ctx, a.Stack) })
	if err != nil {
		return nil, x.failed(a.Stack, err)
	}
	return control.DeployResult{ID: printable(info.ID), Stack: printable(info.Stack), Commit: printable(info.Commit)}, nil
}
