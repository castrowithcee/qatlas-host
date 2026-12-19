package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// exportVolumes is where the system engine keeps its volumes, and the only place an export reads one from. The caller of a
// rootless engine knows the folder of its volumes and checks it.
const exportVolumes = "/var/lib/docker/volumes"

// exportEngine is what the export of a stack asks the container engine; the engine of the size measurement answers it.
type exportEngine interface {
	StackVolumes(ctx context.Context, st stacks.Stack) ([]compose.StackVolume, error)
	ImageFingerprint(ctx context.Context, ref string) (compose.ImageFingerprint, error)
}

// serviceStopper stops some services of a stack; *compose.Deployer implements it.
type serviceStopper interface {
	StopServices(ctx context.Context, st stacks.Stack, services []string, log compose.Logger) error
}

// stackExport answers stack.export.prepare and stack.export.finish.
type stackExport struct {
	d       *dumpService
	moves   *moveCheck
	engine  exportEngine
	stopper serviceStopper
	// dumps is the store of the dumps of exports, apart from those of the regular backup.
	dumps *dumpService
}

func registerStackExportCommands(r *control.Registry, d *dumpService, moves *moveCheck, cfg Config) error {
	x := &stackExport{d: d, moves: moves, dumps: &dumpService{c: d.c, exec: d.exec,
		store: dbdump.Store{Dir: filepath.Join(cfg.StateDir, dbdump.ExportDirName)}}}
	x.engine, _ = d.volumes.(exportEngine)
	x.stopper, _ = cfg.Deployer.(serviceStopper)
	return errors.Join(r.Register(control.StackExportPrepareCommand, inStack(changing(x.handlePrepare), stackField)),
		r.Register(control.StackExportFinishCommand, inStack(changing(x.handleFinish), stackField)))
}

func checkExportStack(name string) error {
	if !backup.ValidStack(name) || !dbdump.ValidStack(name) {
		return control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	return nil
}

func (x *stackExport) handlePrepare(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackExportArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := checkExportStack(a.Stack); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(a.File) || filepath.Clean(a.File) != a.File {
		return nil, control.NewError(control.CodeInvalid, "the file of the archive is not an absolute, clean path")
	}
	if x.engine == nil || x.stopper == nil || x.d.exec == nil || !filepath.IsAbs(x.dumps.store.Dir) {
		return nil, control.NewError(control.CodeNoBackups, "the export of a stack is not available in this version")
	}
	ctx, cancel := context.WithTimeout(ctx, control.StackExportTimeout)
	defer cancel()
	if a.CheckOnly {
		res, _, err := x.parts(ctx, a, false)
		if err == nil {
			_, res.Running, err = x.state(ctx, a.Stack)
		}
		if err != nil {
			return nil, x.failed(a.Stack, err)
		}
		return res, nil
	}
	// The stop would break a dump of the regular backup off.
	if !x.d.running.TryLock() {
		return nil, control.NewError(control.CodeBusy, "the databases are being dumped already; wait for that run to end")
	}
	defer x.d.running.Unlock()
	var res control.StackExportParts
	err := x.d.c.eng.WithStack(ctx, a.Stack, "export", func(ctx context.Context, _ stacks.Stack, _ string) error {
		var st stacks.Stack
		var err error
		if res, st, err = x.parts(ctx, a, true); err != nil {
			return err
		}
		return x.prepare(ctx, st, a.KeepRunning, &res)
	})
	if err != nil {
		x.d.c.log.Warn("stack export failed", "stack", a.Stack, "error", x.failed(a.Stack, err).Error())
		return nil, x.failed(a.Stack, err)
	}
	x.d.c.log.Info("stack export prepared", "stack", a.Stack, "dumps", len(res.Dumps), "keep_running", a.KeepRunning)
	return res, nil
}

// failed is the answer to err with the secrets of the stack removed. An answer of the service stays as it is, unless
// the stack did not start again either, which the person must read.
func (x *stackExport) failed(stack string, err error) error {
	code := control.CodeBackupFailed
	var ce *control.Error
	if ans := runsAnswer(err); errors.As(ans, &ce) {
		if j, ok := err.(interface{ Unwrap() []error }); !ok || len(j.Unwrap()) < 2 {
			return ce
		}
		code = ce.Code
	}
	return control.NewError(code, printable(x.d.c.freeText(control.ContainerKindOwn, stack)(err.Error())))
}

// parts checks everything that can refuse the export and names what the archive is made of. It changes nothing; held
// says the caller holds the run slot of the stack.
func (x *stackExport) parts(ctx context.Context, a control.StackExportArgs, held bool) (control.StackExportParts, stacks.Stack, error) {
	res := control.StackExportParts{Architecture: "linux/" + runtime.GOARCH, DumpDir: filepath.Join(x.dumps.store.Dir, a.Stack),
		Images: []control.StackExportImage{}, Dumps: []control.DumpInfo{}}
	var err error
	if res.Check, err = x.moves.check(ctx, a.Stack, held); err != nil {
		return res, stacks.Stack{}, err
	}
	if !res.Check.CanExport() {
		return res, stacks.Stack{}, exportBlocked(res.Check)
	}
	st, err := x.sourceParts(ctx, a.Stack, &res)
	if err != nil {
		return res, st, err
	}
	if res.Volumes, err = x.volumes(ctx, st); err != nil {
		return res, st, err
	}
	if err := x.checkFile(a.File, res.Volumes); err != nil {
		return res, st, err
	}
	for _, img := range res.Check.Images {
		// An image the engine does not have has no fingerprint.
		f, _ := x.engine.ImageFingerprint(ctx, img.Image)
		res.Images = append(res.Images, control.StackExportImage{Image: img.Image, ID: f.ID, Digests: f.Digests, Architecture: f.Architecture})
	}
	return res, st, fitAnswer(res, "the stack has too many files under version control for one answer")
}

// sourceParts names what the archive takes from the source of the stack.
func (x *stackExport) sourceParts(ctx context.Context, name string, res *control.StackExportParts) (stacks.Stack, error) {
	src, st, err := x.find(name)
	if err != nil {
		return st, err
	}
	res.Source = src.conf.Path
	if st.Folder != stacks.RootFolder {
		res.Folder = st.Folder
	}
	settings := stacks.SettingsPath(st.Name)
	if info, err := os.Lstat(filepath.Join(res.Source, settings)); err == nil && info.Mode().IsRegular() {
		res.Settings = settings
	}
	if res.Commit, res.Versioned, err = src.eng.StackFiles(ctx, st); err != nil {
		return st, err
	}
	res.Folders = []string{}
	rules := stacks.ManualBackup(st).Rules
	if rules == nil {
		return st, nil
	}
	dirs, err := x.d.restoreFolders(st, rules.Paths, false)
	for _, dir := range dirs {
		if rel, rerr := filepath.Rel(filepath.Join(res.Source, res.Folder), dir); rerr == nil {
			res.Folders = append(res.Folders, rel)
		}
	}
	return st, err
}

// find returns the stack with the source that owns its name.
func (x *stackExport) find(name string) (*source, stacks.Stack, error) {
	owned, _, err := x.d.c.eng.ownedStacks()
	if err != nil {
		return nil, stacks.Stack{}, err
	}
	i := slices.IndexFunc(owned, func(o stackRef) bool { return o.st.Name == name })
	if i < 0 {
		return nil, stacks.Stack{}, control.NewError(control.CodeNoSuchStack, "no such stack")
	}
	return owned[i].src, owned[i].st, nil
}

// exportBlocked is the refusal that names every reason the check found.
func exportBlocked(c control.StackMoveCheckResult) error {
	var why []string
	for _, b := range c.Blocks {
		if b.Condition == "" {
			text := b.Reason
			if len(b.Items) > 0 {
				text += " (" + strings.Join(b.Items, ", ") + ")"
			}
			why = append(why, text+". "+b.Fix)
		}
	}
	for _, n := range c.NotChecked {
		if n.Blocker {
			why = append(why, "not checked: "+n.What+", "+n.Reason)
		}
	}
	return control.NewError(control.CodeInvalid, "the stack cannot be exported; nothing was stopped. "+strings.Join(why, " "))
}

// volumes are the named volumes of the stack that are its own. One whose data is not in the folder of the engine is
// refused, since the export reads that folder. One that Docker has not created yet holds no data, so it is only named.
func (x *stackExport) volumes(ctx context.Context, st stacks.Stack) ([]control.StackExportVolume, error) {
	all, err := x.engine.StackVolumes(ctx, st)
	if err != nil {
		return nil, x.d.restoreFailed(st.Name, "the volumes of the stack cannot be read", err)
	}
	out := []control.StackExportVolume{}
	dir := exportVolumes
	for _, v := range all {
		if rootlessEngine(x.moves.engine) {
			dir = path.Dir(path.Dir(v.Mountpoint))
		}
		if v.External {
			continue
		}
		refuse := func(why string) error {
			return control.NewError(control.CodeInvalid, "the stack cannot be exported; nothing was stopped. The volume "+printable(v.Name)+" "+why)
		}
		switch {
		case !stackarchive.ValidVolumeKey(v.Key):
			return nil, refuse("has a key in the compose files that cannot name a folder of the archive")
		case !v.Exists:
			out = append(out, control.StackExportVolume{Key: v.Key, Name: v.Name, Missing: true})
			continue
		case v.Driver != "local" || v.Options:
			return nil, refuse("has a driver or driver options of its own, so its data may lie elsewhere; only plain local volumes can be exported")
		case v.Mountpoint != path.Join(dir, v.Name, "_data"):
			return nil, refuse("lies at " + printable(v.Mountpoint) + "; only volumes in " + dir + " can be exported")
		}
		out = append(out, control.StackExportVolume{Key: v.Key, Name: v.Name, Mountpoint: v.Mountpoint})
	}
	return out, nil
}

// checkFile refuses an archive file inside what the export reads, or inside any source, where Git would see it.
func (x *stackExport) checkFile(file string, vols []control.StackExportVolume) error {
	dirs := []string{filepath.Dir(x.dumps.store.Dir)}
	for _, src := range x.d.c.eng.sources() {
		dirs = append(dirs, src.conf.Path)
	}
	for _, v := range vols {
		if !v.Missing {
			dirs = append(dirs, v.Mountpoint)
		}
	}
	for _, dir := range dirs {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			real = dir
		}
		if strings.HasPrefix(file, dir+"/") || strings.HasPrefix(file, real+"/") {
			return control.NewError(control.CodeInvalid, "the file of the archive must not lie in "+printable(dir)+", which is a stack folder or holds data of the service or of a volume; name a file elsewhere")
		}
	}
	return nil
}

// prepare stops the stack and dumps its databases in the order that keeps the dumps as new as the files: first
// everything that writes into the databases stops, then they are dumped, then they stop. The caller holds the run slot.
func (x *stackExport) prepare(ctx context.Context, st stacks.Stack, keepRunning bool, res *control.StackExportParts) (err error) {
	// What an export that was broken off left.
	if err := x.dumps.store.Remove(st.Name); err != nil {
		return err
	}
	all, running, err := x.state(ctx, st.Name)
	if err != nil {
		return err
	}
	res.Running = running
	up := slices.ContainsFunc(all, isUp)
	stop := up && !keepRunning
	stopping := false
	defer func() {
		if err != nil {
			// The answer is cut to a length, so what the person must do comes first.
			err = errors.Join(x.undo(ctx, st, stopping && res.Running), err)
		}
	}()
	var dbs []string
	for _, ct := range all {
		if dbdump.Detect(ct.Image) != "" {
			dbs = append(dbs, ct.Labels[serviceLabel])
		}
	}
	switch stackWay(st, dbs) {
	case control.DumpWayCommand:
		// The command may reach the database through any service, so it runs while all of them do.
		err = x.command(ctx, st, up, res)
	case control.DumpWayDump:
		if stop {
			stopping = true
			err = x.stopOthers(ctx, st, all, dbs)
		}
		if err == nil {
			err = x.dumpAll(ctx, st.Name, all, res)
		}
	}
	if err != nil || !stop {
		return err
	}
	stopping = true
	return routedErr(x.d.c.eng, st.Name, func(e *engine.Engine) error { return e.StopHeld(ctx, st) })
}

// stopOthers stops every running service of the stack except its databases.
func (x *stackExport) stopOthers(ctx context.Context, st stacks.Stack, all []docker.Container, dbs []string) error {
	var others []string
	for _, ct := range all {
		if s := ct.Labels[serviceLabel]; isUp(ct) && !slices.Contains(dbs, s) && !slices.Contains(others, s) {
			others = append(others, s)
		}
	}
	if len(others) == 0 {
		return nil
	}
	slices.Sort(others)
	return x.stopper.StopServices(ctx, st, others, backupLog{x.d.c.log, st.Name})
}

// dumpAll dumps each database of the stack once. One that does not run is named as skipped; one that fails ends the
// export, so that no archive pretends to hold it.
func (x *stackExport) dumpAll(ctx context.Context, stack string, all []docker.Container, res *control.StackExportParts) error {
	seen := map[string]bool{}
	for _, ct := range all {
		service, kind := ct.Labels[serviceLabel], dbdump.Detect(ct.Image)
		if kind == "" || seen[service] {
			continue
		}
		seen[service] = true
		info := x.dumps.dump(ctx, stack, ct, kind)
		if info.State == control.DumpFailed {
			return errors.New("the dump of the database in " + printable(service) + " failed: " + info.Error)
		}
		if info.File != "" {
			info.File = filepath.Base(info.File)
		}
		res.Dumps = append(res.Dumps, info)
	}
	return nil
}

// state returns the containers of the stack and whether it runs. A stack the operator stopped does not, also when one of
// its containers was started by hand.
func (x *stackExport) state(ctx context.Context, stack string) ([]docker.Container, bool, error) {
	all, err := x.containers(ctx, stack)
	if err != nil {
		return nil, false, err
	}
	cur, _, err := x.d.c.eng.Stack(stack)
	return all, cur.Stopped == nil && slices.ContainsFunc(all, isUp), err
}

// containers are the containers of the own stack, in the order of their services.
func (x *stackExport) containers(ctx context.Context, stack string) ([]docker.Container, error) {
	all, err := x.d.c.docker.List(ctx)
	if err != nil {
		return nil, x.d.c.dockerAnswer(err)
	}
	dirs := x.d.c.stackDirs()
	all = slices.DeleteFunc(all, func(ct docker.Container) bool {
		class, _ := classify(ct.Labels[projectLabel], ct.Labels["com.docker.compose.project.working_dir"], dirs)
		return class != control.ContainerKindOwn || ct.Labels[projectLabel] != stack
	})
	slices.SortStableFunc(all, func(a, b docker.Container) int {
		return strings.Compare(a.Labels[serviceLabel], b.Labels[serviceLabel])
	})
	return all, nil
}

func isUp(ct docker.Container) bool {
	return ct.State == "running" || ct.State == "restarting" || ct.State == "paused"
}

// undo removes the dumps and, with start, starts the stack again. It does not depend on ctx, which may have ended.
func (x *stackExport) undo(ctx context.Context, st stacks.Stack, start bool) error {
	err := x.dumps.store.Remove(st.Name)
	if !start {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), control.StackActionTimeout)
	defer cancel()
	serr := routedErr(x.d.c.eng, st.Name, func(e *engine.Engine) error { return e.StartHeld(ctx, st) })
	if serr != nil {
		x.d.c.log.Error("the stack did not start again after a failed export", "stack", st.Name, "error", x.failed(st.Name, serr).Error())
		return errors.Join(err, errors.New("the stack did not start again: "+serr.Error()+"; start it with 'sudo qhost stack start "+st.Name+"'"))
	}
	return err
}

// command runs the backup command of the stack and keeps its output as the dump.
func (x *stackExport) command(ctx context.Context, st stacks.Stack, up bool, res *control.StackExportParts) error {
	info := control.DumpInfo{Stack: st.Name, Kind: control.DumpKindCommand, State: control.DumpSkipped, Error: "the stack does not run, so its backup command was not run"}
	if up {
		if x.d.copier == nil {
			return control.NewError(control.CodeNoBackups, "backups are not available in this version")
		}
		_, size, err := x.dumps.store.SaveFile(st.Name, commandOutFile, func(w io.Writer) error {
			return x.d.copier.RunCommand(ctx, st, backupLog{x.d.c.log, st.Name}, w)
		})
		if err != nil {
			return errors.New("the backup command of the stack failed: " + err.Error())
		}
		info.State, info.Error, info.File, info.Size = control.DumpSaved, "", commandOutFile, size
	}
	res.Dumps = append(res.Dumps, info)
	return nil
}

func (x *stackExport) handleFinish(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackExportFinishArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := checkExportStack(a.Stack); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, control.StackActionTimeout)
	defer cancel()
	err := x.dumps.store.Remove(a.Stack)
	switch {
	case a.Start:
		// The start counts more than the dumps, which the next export removes.
		err = errors.Join(x.d.c.eng.StackAction(ctx, a.Stack, engine.ActionStart), err)
	case err == nil && a.Commit != "":
		err = x.unchanged(ctx, a)
	}
	if err != nil {
		return nil, x.failed(a.Stack, err)
	}
	x.d.c.log.Info("stack export ended", "stack", a.Stack, "started_again", a.Start, "checked", a.Commit != "")
	return a, nil
}

// unchanged refuses when the stack is not as the preparation left it: the files the archive holds would then not fit
// the manifest or each other.
func (x *stackExport) unchanged(ctx context.Context, a control.StackExportFinishArgs) error {
	src, st, err := x.find(a.Stack)
	if err != nil {
		return err
	}
	moved, err := src.eng.StackMoved(ctx, st, a.Commit)
	if err != nil {
		return err
	}
	changes, err := src.eng.Changes(ctx)
	if err != nil {
		return err
	}
	if moved || slices.ContainsFunc(changes, func(c engine.Change) bool { return c.Stack == a.Stack }) {
		return control.NewError(control.CodeStackAction, "the files of the stack changed while the archive was written; export it again")
	}
	if a.KeepRunning {
		return nil
	}
	all, err := x.containers(ctx, a.Stack)
	if err == nil && slices.ContainsFunc(all, isUp) {
		err = control.NewError(control.CodeStackAction, "the stack was started while the archive was written, so its data did not stand still; export it again")
	}
	return err
}
