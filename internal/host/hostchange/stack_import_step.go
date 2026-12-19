package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path"
	"slices"
	"strings"
	"syscall"
)

// importHost is what the step of the import takes from the host; tests replace it.
type importHost struct {
	// stage, dumps and volumes are StackImportStage, DeployStageDir and dockerVolumes.
	stage, dumps, volumes string
	// run runs a program and returns its standard output; the error holds what it said.
	run func(ctx context.Context, argv ...string) (string, error)
	// runAs is run for the engine of a user, with the rights of that user.
	runAs  func(uid, gid int) func(ctx context.Context, argv ...string) (string, error)
	chown  func(name string, uid, gid int) error
	mounts func() ([]string, error)
}

var importEnv = importHost{stage: StackImportStage, dumps: DeployStageDir, volumes: dockerVolumes, run: runImportCommand, runAs: runAsUser, chown: os.Lchown, mounts: mountPoints}

// runImportCommand runs a program in a process group of its own, so that Ctrl-C reaches the step, which takes the
// import back, and not the program it needs for that.
func runImportCommand(ctx context.Context, argv ...string) (string, error) {
	cmd := systemCommand(ctx, Command{Argv: argv})
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return importOutput(ctx, cmd)
}

// importRun is one import with what it made so far, which is what a failure takes back.
type importRun struct {
	h          importHost
	r          StackImportRequest
	passphrase string
	progress   io.Writer
	parts      StackImportParts
	// ctx reaches the deploy service of the engine of the import, also when it is taken back.
	ctx context.Context
	// eng is the rootless engine, nil for the system engine, and uid and gid are who gets what belongs to nobody else: its
	// user, or root. byRoot says that root made the folder for that user.
	eng      *RootlessEngine
	uid, gid int
	byRoot   bool

	// parents are the folders made above the folder, the topmost first; folder is the one the import made.
	parents []string
	folder  fs.FileInfo
	volumes []string
	dumps   bool
	access  StackImportAccess
	// asked says that the deploy service was asked to bind the folder or to commit it, so it may know it.
	asked bool
	// commit is the commit of the import in a source that exists, revert the one that takes it back.
	commit, revert string
	// joined are the services that joined the network with the proxy before the first run, joinErr why one did not.
	joined  map[string]bool
	joinErr map[string]error
	// images are those that were here before, by reference, and built the images the Compose project had.
	images map[string]bool
	built  map[string]bool
	looked bool
}

// runStackImportStep imports the stack. The arguments are the archive, the folder, the checksum and the source that
// exists, if any. Whatever fails before the stack runs, also an interrupt, is taken back before it returns; the routes
// and ports that follow never take the import back.
func runStackImportStep(ctx context.Context, c Command) error {
	r, enable, err := parseStackImport(c.Argv[1:])
	if err != nil || enable || len(c.Secret) == 0 {
		return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	signals, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	// The signals stay caught until everything is taken back.
	defer stop()
	x := &importRun{h: importEnv, r: r, passphrase: string(c.Secret), progress: liveOf(ctx)}
	run := signals
	if r.Engine != "" {
		var eng *RootlessEngine
		if run, eng, err = stackImport.Engine(signals, r.Engine); err == nil {
			err = x.attach(eng)
		}
		if err != nil {
			return fmt.Errorf("the engine %s cannot be used; nothing was imported: %w", r.Engine, err)
		}
	}
	return x.run(run)
}

type importStep struct {
	text string
	do   func(context.Context) error
}

// steps are the steps of the import in their order. A source that exists gets the files last, so that they lie in it
// uncommitted only for a short time.
func (x *importRun) steps() []importStep {
	files, volumes, dumps := importStep{"Copying the files of the stack", x.files}, importStep{"Creating and filling the volumes", x.fillVolumes}, importStep{"Placing the dumps", x.placeDumps}
	out := []importStep{{"Unpacking and checking the archive", x.unpack}, {"Looking at what this host has", x.look}}
	if x.r.Into != "" {
		files.do = x.filesInto
		out = append(out, volumes, dumps, files, importStep{"Committing the stack into the source", x.commitInto})
	} else {
		out = append(out, files, volumes, dumps, importStep{"Giving the deploy service access to the folder", x.grant}, importStep{"Binding the folder as a source", x.bind})
	}
	return append(out, importStep{"Pulling the images and loading the dumps", x.load}, importStep{"Starting the stack and waiting for its first run", x.start})
}

func (x *importRun) run(ctx context.Context) error {
	x.ctx = ctx
	defer os.RemoveAll(x.h.stage)
	for _, s := range x.steps() {
		_, _ = fmt.Fprintln(x.progress, s.text+" ...")
		err := ctx.Err()
		if err == nil {
			err = s.do(ctx)
		}
		if err != nil {
			if ctx.Err() != nil {
				err = errors.New("the import was interrupted")
			}
			return x.undo(err)
		}
	}
	_ = x.remove(context.WithoutCancel(ctx), path.Join(x.h.dumps, x.parts.Stack))
	x.setUp(ctx)
	return nil
}

func (x *importRun) unpack(ctx context.Context) error {
	if err := os.RemoveAll(x.h.stage); err != nil {
		return err
	}
	if err := os.MkdirAll(path.Dir(x.h.stage), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(x.h.stage, 0o700); err != nil {
		return err
	}
	p, err := stackImport.Unpack(ctx, x.r, x.passphrase, x.h.stage)
	if err != nil {
		return err
	}
	bad := !restoreStack.MatchString(p.Stack)
	for _, v := range p.Volumes {
		bad = bad || !volumeName.MatchString(v.Name) || path.Base(v.Key) != v.Key || v.Key == ".."
	}
	for _, d := range p.Dumps {
		bad = bad || !restoreService.MatchString(d.Service) || !restoreDumpFile.MatchString(d.File)
	}
	if bad {
		return errors.New("the archive names a stack, a volume or a dump that cannot be used")
	}
	x.parts = p
	return x.checkStage(ctx)
}

// look checks once more, with everything unpacked, that nothing the import makes is there, and notes the images.
func (x *importRun) look(ctx context.Context) error {
	if err := checkNewFolder(x.r.Folder); err != nil {
		return err
	}
	for _, v := range x.parts.Volumes {
		if there, err := x.volumeThere(ctx, v.Name); err != nil {
			return err
		} else if there {
			return fmt.Errorf("the volume %s exists already, and an import never writes into one that is there", v.Name)
		}
	}
	x.images = map[string]bool{}
	for _, ref := range x.parts.Images {
		there, err := x.imageThere(ctx, ref)
		if err != nil {
			return err
		}
		x.images[ref] = there
	}
	var err error
	if x.built, err = x.builtImages(ctx); err != nil {
		return err
	}
	x.looked = true
	return nil
}

func (x *importRun) lines(ctx context.Context, argv ...string) ([]string, error) {
	out, err := x.h.run(ctx, argv...)
	return strings.Fields(out), err
}

func (x *importRun) volumeThere(ctx context.Context, name string) (bool, error) {
	// The filter takes a part of a name.
	names, err := x.lines(ctx, "docker", "volume", "ls", "--format", "{{.Name}}", "--filter", "name="+name)
	return slices.Contains(names, name), err
}

func (x *importRun) imageThere(ctx context.Context, ref string) (bool, error) {
	_, err := x.h.run(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", "--", ref)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "no such image") {
		return false, nil
	}
	return err == nil, err
}

// builtImages are the images Compose built for the project.
func (x *importRun) builtImages(ctx context.Context) (map[string]bool, error) {
	ids, err := x.lines(ctx, "docker", "image", "ls", "--quiet", "--no-trunc", "--filter", "label="+composeProjectLabel+"="+x.parts.Stack)
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

const (
	composeProjectLabel = "com.docker.compose.project"
	composeVolumeLabel  = "com.docker.compose.volume"
)

// own gives an entry to root or to the user of the rootless engine, without write permission for anybody else: the number
// of an owner from the old host may be another account here.
func (x *importRun) own(name string, mode fs.FileMode) error {
	if err := x.h.chown(name, x.uid, x.gid); err != nil {
		return err
	}
	return os.Chmod(name, mode)
}

// stackFolder gives the stack folder in the private folder and its secrets.env to the owner of the import (own) and
// returns it.
func (x *importRun) stackFolder() (string, error) {
	from := path.Join(x.h.stage, "stack")
	info, err := os.Lstat(from)
	if err != nil || !info.IsDir() {
		return "", errors.New("the archive has no stack folder")
	}
	if err := x.own(from, info.Mode().Perm()&0o755|0o700); err != nil {
		return "", err
	}
	return from, x.secrets(path.Join(from, secretsFile))
}

// files completes the stack folder in the private folder and copies it to its place.
func (x *importRun) files(ctx context.Context) error {
	from, err := x.stackFolder()
	if err != nil {
		return err
	}
	if err := x.settings(from); err != nil {
		return err
	}
	if x.eng != nil {
		if err := x.makeEngineFolder(); err != nil {
			return err
		}
		return x.placeFolder(ctx, from)
	}
	if err := x.makeFolder(); err != nil {
		return err
	}
	return x.copy(ctx, from, x.r.Folder)
}

func (x *importRun) secrets(name string) error {
	info, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("secrets.env of the archive is no file")
	}
	return x.own(name, 0o600)
}

// settings puts the settings of the stack where the source keeps them. The archive holds nothing at that place.
func (x *importRun) settings(stack string) error {
	dir := path.Join(stack, ".qatlas")
	if _, err := os.Lstat(path.Join(x.h.stage, "settings.yaml")); errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(dir); err != nil {
			return nil
		}
		return x.own(dir, 0o755)
	}
	for _, d := range []string{dir, path.Join(dir, "qhost")} {
		if err := os.Mkdir(d, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := x.own(d, 0o755); err != nil {
			return err
		}
	}
	name := path.Join(dir, "qhost", x.parts.Stack+".yaml")
	if err := os.Rename(path.Join(x.h.stage, "settings.yaml"), name); err != nil {
		return err
	}
	return x.own(name, 0o644)
}

// makeFolder makes the folder and what is missing above it, for root.
func (x *importRun) makeFolder() error {
	if err := checkNewFolder(x.r.Folder); err != nil {
		return err
	}
	var missing []string
	for dir := path.Dir(x.r.Folder); ; dir = path.Dir(dir) {
		if _, err := os.Lstat(dir); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		missing = append(missing, dir)
	}
	slices.Reverse(missing)
	for _, dir := range append(missing, x.r.Folder) {
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
		if dir != x.r.Folder {
			x.parents = append(x.parents, dir)
		}
	}
	var err error
	x.folder, err = os.Lstat(x.r.Folder)
	return err
}

// copy copies the folder from over the folder to with owners, modes, times and links, but not with the SELinux labels of
// the private folder: the files get those of their new place. cp -a --no-preserve=context would still copy the label, as
// the extended attribute security.selinux.
func (x *importRun) copy(ctx context.Context, from, to string) error {
	_, err := x.h.run(ctx, "cp", "-dR", "--preserve=mode,ownership,timestamps,links", "-T", "--", from, to)
	return err
}

func (x *importRun) fillVolumes(ctx context.Context) error {
	for _, v := range x.parts.Volumes {
		if there, err := x.volumeThere(ctx, v.Name); err != nil || there {
			return errors.Join(err, fmt.Errorf("the volume %s came up meanwhile", v.Name))
		}
		x.volumes = append(x.volumes, v.Name)
		// Compose takes a volume for its own by these labels.
		if _, err := x.h.run(ctx, "docker", "volume", "create", "--label", composeProjectLabel+"="+x.parts.Stack, "--label", composeVolumeLabel+"="+v.Key, "--", v.Name); err != nil {
			return err
		}
		to := path.Join(x.h.volumes, v.Name, "_data")
		out, err := x.h.run(ctx, "docker", "volume", "inspect", "--format", "{{.Mountpoint}}", "--", v.Name)
		if err != nil {
			return err
		}
		if strings.TrimSpace(out) != to {
			return fmt.Errorf("the volume %s lies at %s; only volumes in %s can be filled", v.Name, strings.TrimSpace(out), x.h.volumes)
		}
		if err := x.fill(ctx, path.Join(x.h.stage, "volumes", v.Key), to); err != nil {
			return err
		}
	}
	return nil
}

// placeDumps puts the dumps where the deploy service reads them.
func (x *importRun) placeDumps(ctx context.Context) error {
	if x.eng != nil {
		return x.placeEngineDumps(ctx)
	}
	dir := path.Join(x.h.dumps, x.parts.Stack)
	if len(x.parts.Dumps) > 0 {
		x.dumps = true
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	for _, d := range x.parts.Dumps {
		if err := x.placeDump(path.Join(x.h.stage, "dumps", d.File), path.Join(dir, d.File)); err != nil {
			return fmt.Errorf("the dump of %s: %w", d.Service, err)
		}
	}
	return nil
}

// load empties the private folder first: the images need the space.
func (x *importRun) load(ctx context.Context) error {
	if err := os.RemoveAll(x.h.stage); err != nil {
		return err
	}
	return stackImport.Load(ctx, x.parts)
}

func (x *importRun) placeDump(from, to string) error {
	in, err := os.OpenFile(from, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func (x *importRun) grant(ctx context.Context) (err error) {
	x.access, err = stackImport.Access(ctx, x.r.Folder)
	return err
}

func (x *importRun) bind(ctx context.Context) error {
	x.asked = true
	return stackImport.Bind(ctx, x.r.Folder, x.parts)
}

func (x *importRun) start(ctx context.Context) error {
	x.join(ctx)
	note, err := stackImport.Start(ctx, x.parts.Stack)
	if err == nil && note != "" {
		_, _ = fmt.Fprintln(x.progress, "Note: "+note)
	}
	return err
}

// mountPoints lists the mount points of the host.
func mountPoints() ([]string, error) {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	var out []string
	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) > 4 {
			// The kernel writes a space in a path as \040; such a path still starts with the folder it lies in.
			out = append(out, f[4])
		}
	}
	return out, nil
}
