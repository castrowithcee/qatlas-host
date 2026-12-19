package service

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// dumpDirName is the folder of the dumps in the state folder; the regular backup saves the state folder.
const dumpDirName = dbdump.DirName

// dumpTimeout bounds the dump of one database.
const dumpTimeout = 2 * time.Hour

// dumpResultFormat is the format number of the result file of the dumps.
const dumpResultFormat = 1

// dumpService dumps the databases of the own stacks of the engine.
type dumpService struct {
	c     *containerService
	exec  dbdump.Exec
	store dbdump.Store
	// copier makes the command and the copy of backup.database; nil leaves those stacks failed.
	copier DataCopier
	// load and volumes serve the restore of a stack; without either it is not available.
	load    dbdump.Load
	volumes RestoreVolumes
	// creator makes the containers of a stack this host lacks.
	creator stackCreator
	// running lets one run at a time dump, a second is refused as busy.
	running sync.Mutex
}

// DataCopier is what the dumps ask of the backups for a stack with backup.database; *backup.Manager implements it.
type DataCopier interface {
	RunCommand(ctx context.Context, st stacks.Stack, log backup.Logger, w io.Writer) error
	CopyStopped(ctx context.Context, st stacks.Stack, log backup.Logger, save backup.Saver) (time.Duration, error)
}

var _ DataCopier = (*backup.Manager)(nil)

// registerDumpCommand registers backup.dumps and the commands of the restore and of the export of a stack. A service without exec
// answers that dumps are not available.
func registerDumpCommand(r *control.Registry, c *containerService, cfg Config, moves *moveCheck) error {
	copier, _ := cfg.Backups.(DataCopier)
	d := &dumpService{c: c, exec: cfg.DumpExec, copier: copier, load: cfg.DumpLoad, store: dbdump.Store{Dir: filepath.Join(cfg.StateDir, dumpDirName)}}
	if cfg.Sizes != nil && cfg.Sizes.Measurer != nil && cfg.Sizes.Measurer.Engine != nil {
		d.volumes = cfg.Sizes.Measurer.Engine
	}
	d.creator, _ = cfg.Deployer.(stackCreator)
	c.dumps = d
	for name, cmd := range map[string]control.Command{
		control.BackupDumpsCommand: changing(d.handle), control.BackupDumpsLastCommand: reading(d.handleLast),
		control.BackupRestorePartsCommand: reading(d.handleParts), control.BackupDumpLoadCommand: changing(d.handleLoad),
		control.BackupRestoreCreateCommand: changing(d.handleCreate), control.BackupEngineCommand: reading(d.handleEngine),
	} {
		if err := r.Register(name, cmd); err != nil {
			return err
		}
	}
	return registerStackExportCommands(r, d, moves, cfg)
}

func (d *dumpService) handle(ctx context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	if d.exec == nil || !filepath.IsAbs(d.store.Dir) {
		return nil, control.NewError(control.CodeNoBackups, "dumps of databases are not available in this version")
	}
	if !d.running.TryLock() {
		return nil, control.NewError(control.CodeBusy, "the databases are being dumped already; wait for that run to end")
	}
	defer d.running.Unlock()
	ctx, cancel := context.WithTimeout(ctx, control.BackupDumpsTimeout)
	defer cancel()
	all, err := d.c.docker.List(ctx)
	if err != nil {
		return nil, d.c.dockerAnswer(err)
	}
	res := control.BackupDumpsResult{Started: d.c.now().UTC(), Dir: d.store.Dir, Dumps: []control.DumpInfo{}}
	keep := map[string][]string{}
	own := d.c.stackDirs()
	for _, ct := range all {
		stack := ct.Labels[projectLabel]
		kind := dbdump.Detect(ct.Image)
		if class, _ := classify(stack, ct.Labels["com.docker.compose.project.working_dir"], own); class != control.ContainerKindOwn || kind == "" {
			continue
		}
		info := d.dump(ctx, stack, ct, kind)
		if info.State == control.DumpSaved {
			keep[stack] = append(keep[stack], filepath.Base(info.File))
		}
		res.Dumps = append(res.Dumps, info)
	}
	res.Dumps = append(res.Dumps, d.settingDumps(ctx, keep)...)
	if err := d.store.Keep(keep); err != nil {
		d.c.log.Warn("older dumps could not be removed", "error", err)
	}
	res.Finished = d.c.now().UTC()
	data, err := json.Marshal(struct {
		Format int `json:"format"`
		control.BackupDumpsResult
	}{dumpResultFormat, res})
	if err == nil {
		err = d.store.WriteResult(data)
	}
	if err != nil {
		d.c.log.Warn("the result of the dumps could not be kept", "error", err)
	}
	return res, fitAnswer(res, "the result of the dumps is too large for one answer; read it in "+filepath.Join(d.store.Dir, dbdump.ResultFile))
}

// dump dumps the database of kind in the container ct of stack into the store. A container that does not run is
// skipped: its files rest, so the backup saves them as they are.
func (d *dumpService) dump(ctx context.Context, stack string, ct docker.Container, kind dbdump.Kind) control.DumpInfo {
	service := ct.Labels[serviceLabel]
	info := control.DumpInfo{Stack: printable(stack), Service: printable(service), Container: printable(ct.Name), Kind: string(kind)}
	if ct.State != "running" {
		info.State, info.Error = control.DumpSkipped, "the container does not run, so its files rest and the backup saves them as they are"
		return info
	}
	ctx, cancel := context.WithTimeout(ctx, dumpTimeout)
	defer cancel()
	start := d.c.now()
	file, size, err := d.store.Save(stack, service, kind, func(w io.Writer) error {
		return d.exec(ctx, ct.ID, dbdump.Command(kind), w)
	})
	if err != nil {
		info.State, info.Error = control.DumpFailed, printable(d.c.freeText(control.ContainerKindOwn, stack)(err.Error()))
		d.c.log.Warn("dump failed", "stack", stack, "service", service, "kind", kind, "error", info.Error)
		return info
	}
	d.c.log.Info("dump saved", "stack", stack, "service", service, "kind", kind, "bytes", size, "seconds", int(d.c.now().Sub(start).Seconds()))
	info.State, info.File, info.Size = control.DumpSaved, printable(file), size
	return info
}
