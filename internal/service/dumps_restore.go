package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/docker"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// RestoreVolumes is what the restore of a stack asks the container engine about the named volumes of a stack; the
// engine of the size measurement implements it.
type RestoreVolumes interface {
	VolumeNames(ctx context.Context, st stacks.Stack) (map[string]string, error)
	VolumeMountpoint(ctx context.Context, volume string) (string, error)
}

func (d *dumpService) unavailableRestore() error {
	return control.NewError(control.CodeNoBackups, "the restore of a stack is not available in this version")
}

// handleParts answers backup.restore.parts: the parts of the stack the backup settings name, as a backup before
// an update saves them, and its database containers.
func (d *dumpService) handleParts(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.RestorePartsArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if !backup.ValidStack(a.Stack) {
		return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	if d.volumes == nil || d.load == nil {
		return nil, d.unavailableRestore()
	}
	st, err := ownedStack(d.c.eng, a.Stack)
	if err != nil {
		return nil, err
	}
	res := control.RestoreParts{Stack: st.Name, Folders: []string{}, Volumes: []control.RestoreVolume{}, Dumps: []control.RestoreDump{}}
	all, err := d.c.docker.List(ctx)
	if err != nil {
		return nil, d.c.dockerAnswer(err)
	}
	state, _, err := d.c.eng.Stack(st.Name)
	if err != nil {
		return nil, d.restoreFailed(st.Name, "the state of the stack cannot be read", err)
	}
	bare := !slices.ContainsFunc(all, func(ct docker.Container) bool { return ct.Labels[projectLabel] == st.Name })
	res.First = state.NeverDeployed()
	if rules := restoreRules(st, bare); rules != nil {
		if res.Folders, err = d.restoreFolders(st, rules.Paths, bare); err != nil {
			return nil, err
		}
		if res.Volumes, err = d.restoreVolumes(ctx, st, rules.Volumes); err != nil {
			return nil, err
		}
	}
	res.Create = bare || slices.ContainsFunc(res.Volumes, func(v control.RestoreVolume) bool { return v.Missing })
	planned := all
	if bare {
		if planned, err = d.plannedContainers(ctx, st); err != nil {
			return nil, err
		}
	}
	kinds := d.restoreDumps(st, planned, &res)
	res.AnonymousVolumes = d.anonymousVolumes(ctx, st.Name, all)
	if res.Way = stackWay(st, kinds); res.Way != control.DumpWayDump {
		res.Dumps = []control.RestoreDump{}
	}
	return res, fitAnswer(res, "the parts of the stack are too many for one answer")
}

// restoreDumps adds the dumps of the databases among the containers to res and returns their kinds.
func (d *dumpService) restoreDumps(st stacks.Stack, containers []docker.Container, res *control.RestoreParts) (kinds []string) {
	for _, ct := range containers {
		service, kind := ct.Labels[serviceLabel], dbdump.Detect(ct.Image)
		if !d.ownDatabase(st.Name, ct) || slices.ContainsFunc(res.Dumps, func(r control.RestoreDump) bool { return r.Service == service }) {
			continue
		}
		res.Dumps = append(res.Dumps, control.RestoreDump{Service: service, Kind: string(kind), File: dbdump.FileName(service, kind)})
		if !slices.Contains(kinds, string(kind)) {
			kinds = append(kinds, string(kind))
		}
	}
	slices.SortFunc(res.Dumps, func(a, b control.RestoreDump) int { return strings.Compare(a.Service, b.Service) })
	return kinds
}

// anonymousVolume is the name Docker gives a volume a container makes without a name.
var anonymousVolume = regexp.MustCompile(`^[0-9a-f]{64}$`)

// anonymousVolumes reports whether a container of the own stack mounts an anonymous volume. A container that cannot
// be inspected counts as none, since the answer only adds a note to the question.
func (d *dumpService) anonymousVolumes(ctx context.Context, stack string, all []docker.Container) bool {
	own := d.c.stackDirs()
	for _, ct := range all {
		if class, _ := classify(ct.Labels[projectLabel], ct.Labels["com.docker.compose.project.working_dir"], own); class != control.ContainerKindOwn ||
			ct.Labels[projectLabel] != stack {
			continue
		}
		det, err := d.c.docker.Inspect(ctx, ct.ID)
		if err != nil {
			continue
		}
		if slices.ContainsFunc(det.Mounts, func(m docker.Mount) bool { return m.Type == "volume" && anonymousVolume.MatchString(m.Name) }) {
			return true
		}
	}
	return false
}

// restoreFailed is the answer to a part of the stack that cannot be read, its text redacted.
func (d *dumpService) restoreFailed(stack, what string, err error) error {
	return control.NewError(control.CodeBackupFailed, what+": "+printable(d.c.freeText(control.ContainerKindOwn, stack)(err.Error())))
}

// restoreFolders are the data folders of paths below the folder of the stack, never through a link: those that exist, and
// with missing also the others, which the restore makes.
func (d *dumpService) restoreFolders(st stacks.Stack, paths []string, missing bool) ([]string, error) {
	abs, err := filepath.Abs(st.Dir)
	if err != nil {
		return nil, d.restoreFailed(st.Name, "the folder of the stack cannot be read", err)
	}
	out := []string{}
	for _, rel := range paths {
		dir, exists, err := stacks.ResolveDir(abs, rel)
		if err != nil {
			return nil, d.restoreFailed(st.Name, "the data folder "+printable(rel)+" cannot be used", err)
		}
		if exists || missing {
			out = append(out, dir)
		}
	}
	return out, nil
}

// restoreVolumes are the Docker volumes of the volume keys with their folders on the host; one that does not exist yet is
// missing when the stack makes it itself as a plain local volume.
func (d *dumpService) restoreVolumes(ctx context.Context, st stacks.Stack, keys []string) ([]control.RestoreVolume, error) {
	out := []control.RestoreVolume{}
	if len(keys) == 0 {
		return out, nil
	}
	names, err := d.volumes.VolumeNames(ctx, st)
	if err != nil {
		return nil, d.restoreFailed(st.Name, "the volumes of the stack cannot be read", err)
	}
	for _, key := range keys {
		name, ok := names[key]
		if !ok {
			return nil, d.restoreFailed(st.Name, "the volume "+printable(key)+" cannot be read", errors.New("it is not a volume of the Compose configuration"))
		}
		mount, err := d.volumes.VolumeMountpoint(ctx, name)
		if err != nil {
			if err := d.creatable(ctx, st, key, err); err != nil {
				return nil, err
			}
			out = append(out, control.RestoreVolume{Name: name, Missing: true})
			continue
		}
		out = append(out, control.RestoreVolume{Name: name, Mountpoint: mount})
	}
	return out, nil
}

// ownContainer reports whether ct is a container of the own stack.
func (d *dumpService) ownContainer(stack string, ct docker.Container) bool {
	class, _ := classify(ct.Labels[projectLabel], ct.Labels["com.docker.compose.project.working_dir"], d.c.stackDirs())
	return class == control.ContainerKindOwn && ct.Labels[projectLabel] == stack
}

// ownDatabase reports whether ct is a database container of the own stack, of a kind qhost loads, whose service
// can name the file of its dump.
func (d *dumpService) ownDatabase(stack string, ct docker.Container) bool {
	return d.ownContainer(stack, ct) && dbdump.Detect(ct.Image) != "" && dbdump.ValidService(ct.Labels[serviceLabel])
}

// handleLoad answers backup.dump.load under the run slot of the stack, so no run starts the stack meanwhile.
func (d *dumpService) handleLoad(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.DumpLoadArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if !backup.ValidStack(a.Stack) || !dbdump.ValidStack(a.Stack) || !dbdump.ValidService(a.Service) {
		return nil, control.NewError(control.CodeInvalid, "the stack or service name is not valid")
	}
	if d.load == nil {
		return nil, d.unavailableRestore()
	}
	var kind dbdump.Kind
	err := d.c.eng.WithStack(ctx, a.Stack, "dump load", func(ctx context.Context, st stacks.Stack, _ string) (err error) {
		kind, err = d.loadInto(ctx, st.Name, a.Service)
		return err
	})
	if err != nil {
		var ce *control.Error
		if ans := runsAnswer(err); errors.As(ans, &ce) {
			d.c.log.Warn("dump load failed", "stack", a.Stack, "service", a.Service, "error", ce.Message)
			return nil, ans
		}
		text := printable(d.c.freeText(control.ContainerKindOwn, a.Stack)(err.Error()))
		d.c.log.Warn("dump load failed", "stack", a.Stack, "service", a.Service, "kind", kind, "error", text)
		return nil, control.NewError(control.CodeBackupFailed, "the dump of "+printable(a.Service)+" could not be loaded: "+text)
	}
	d.c.log.Info("dump loaded", "stack", a.Stack, "service", a.Service, "kind", kind)
	return control.DumpLoadArgs{Stack: a.Stack, Service: a.Service, Kind: string(kind)}, nil
}

// loadInto loads the dump a restore left for the service into its database container, which is started first when it does
// not run. The caller holds the run slot of the stack.
func (d *dumpService) loadInto(ctx context.Context, stack, service string) (kind dbdump.Kind, err error) {
	ctx, cancel := context.WithTimeout(ctx, dumpTimeout)
	defer cancel()
	var all []docker.Container
	if err := d.patiently(ctx, func() (err error) { all, err = d.c.docker.List(ctx); return err }); err != nil {
		return kind, d.c.dockerAnswer(err)
	}
	i := slices.IndexFunc(all, func(ct docker.Container) bool {
		return d.ownDatabase(stack, ct) && ct.Labels[serviceLabel] == service
	})
	if i < 0 {
		return kind, control.NewError(control.CodeInvalid, "the stack has no database container of the service "+printable(service))
	}
	ct := all[i]
	kind = dbdump.Detect(ct.Image)
	f, err := d.stagedDump(stack, dbdump.FileName(service, kind))
	if err != nil {
		return kind, control.NewError(control.CodeNoSuchBackup, "no dump of the service "+printable(service)+" was left for the restore")
	}
	defer f.Close()
	if ct.State != "running" {
		if err := d.patiently(ctx, func() error { return d.c.docker.Start(ctx, ct.ID) }); err != nil {
			return kind, d.c.dockerAnswer(err)
		}
		// The script waits until the database answers; the wait for health only spares it the start.
		if err := d.patiently(ctx, func() error {
			_, err := d.c.docker.WaitHealthy(ctx, []string{ct.ID}, docker.WaitOptions{Deadline: d.c.wait})
			return err
		}); err != nil {
			return kind, d.c.dockerAnswer(err)
		}
	}
	return kind, d.load(ctx, ct.ID, dbdump.LoadCommand(kind), f)
}

// engineTries is how often a request of the restore is sent to an engine that does not answer in time.
const engineTries = 3

// patiently repeats do while the engine does not answer in time, because giving up here leaves the stack stopped with
// its data partly restored. do must be safe to repeat, as starting a container that runs is.
func (d *dumpService) patiently(ctx context.Context, do func() error) error {
	for try := 1; ; try++ {
		err := do()
		var de *docker.Error
		if try == engineTries || ctx.Err() != nil || !errors.As(err, &de) || de.Code != output.CodeTimeout {
			return err
		}
		d.c.log.Warn("container engine did not answer in time during a restore, asking again", "try", try)
	}
}

// stagedDump opens the file name the restore left for stack, never through a link.
func (d *dumpService) stagedDump(stack, name string) (*os.File, error) {
	dir, err := nofollow.Open(filepath.Dir(d.store.Dir), dbdump.StageDirName+"/"+stack)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := dir.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("not a file")
	}
	return f, nil
}
