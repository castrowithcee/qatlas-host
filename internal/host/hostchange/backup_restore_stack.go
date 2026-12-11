package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// ActionBackupRestoreStack brings a stack of the system engine back from a snapshot: <target> <snapshot> <stack>
// followed by the parts RestoreStackParts makes of the answer of the deploy service.
const ActionBackupRestoreStack = "backup.restore-stack"

const (
	// deployStateDir is the state folder of the deploy service of the system engine; DeployDumpDir holds the last
	// dump of each stack and DeployStageDir the dumps a restore leaves there to load, a folder per stack (the folders
	// of the package dbdump, which the host part cannot import; a test of the command surface holds them together).
	deployStateDir = "/var/lib/qhost-deploy"
	DeployDumpDir  = deployStateDir + "/dumps"
	DeployStageDir = deployStateDir + "/restore"
	// dockerVolumes is where the system engine keeps its volumes and the regular backup saves them.
	dockerVolumes = "/var/lib/docker/volumes"

	stepStackRestoreStop  = "stack-restore-stop"
	stepStackRestoreData  = "stack-restore-data"
	stepStackDumpLoad     = "stack-dump-load"
	stepStackRestoreStart = "stack-restore-start"

	// stackDataTimeout bounds the copy of one folder or volume, stackCallTimeout a stop or start of the stack and
	// stackLoadTimeout the load of one dump.
	stackDataTimeout = 6 * time.Hour
	stackCallTimeout = 15 * time.Minute
	stackLoadTimeout = 2*time.Hour + time.Minute

	// The ways a stack has its database saved, the DumpWay values of the deploy service.
	wayDump    = "dump"
	wayCommand = "command"
	wayStop    = "stop"
	wayFiles   = "files"
)

// StackParts is what the deploy service names for the restore of a stack: the way it saves its database, its
// data folders, its volumes and, for the way dump, its databases.
type StackParts struct {
	Way     string
	Folders []string
	Volumes []StackVolume
	Dumps   []StackDump
	// Anonymous says a container of the stack uses an anonymous volume, which a restore leaves as it is.
	Anonymous bool
}

// StackVolume is a Docker volume and its folder on the host.
type StackVolume struct{ Name, Mountpoint string }

// StackDump is a database container by its Compose service, the kind of its database and the name of the file of its
// dump in the folder of the stack.
type StackDump struct{ Service, Kind, File string }

// StackRestore is what the restore of a stack asks of the deploy service of the system engine.
type StackRestore interface {
	Parts(ctx context.Context, stack string) (StackParts, error)
	// Stop stops the stack and keeps it stopped until Start; Start starts it and checks it.
	Stop(ctx context.Context, stack string) error
	Start(ctx context.Context, stack string) error
	// LoadDump loads the dump left in the state folder of the service into the database container of service.
	LoadDump(ctx context.Context, stack, service string) error
}

type noStackRestore struct{}

func (noStackRestore) Parts(context.Context, string) (StackParts, error) {
	return StackParts{}, errNoStackService
}
func (noStackRestore) Stop(context.Context, string) error             { return errNoStackService }
func (noStackRestore) Start(context.Context, string) error            { return errNoStackService }
func (noStackRestore) LoadDump(context.Context, string, string) error { return errNoStackService }

var stackRestore StackRestore = noStackRestore{}

// SetStackRestore connects the restore of a stack to the deploy service; the command line does it at start.
func SetStackRestore(s StackRestore) { stackRestore = s }

var (
	volumeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	// The names of the dumps as the deploy service keeps them: a folder per stack, a file per Compose service.
	restoreStack    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	restoreService  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)
	restoreKind     = regexp.MustCompile(`^[a-z]{1,20}$`)
	restoreDumpFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,80}$`)
)

// volumeData is the folder of the content of a volume of the system engine.
func volumeData(name string) string { return path.Join(dockerVolumes, name, "_data") }

// RestoreStackParts turns the answer of the deploy service into the arguments of ActionBackupRestoreStack after
// the stack: way=<way>, then folder=<path>, volume=<name> and dump=<kind>/<service>/<file> for each, and anonymous=yes
// when the stack uses anonymous volumes. It refuses a volume
// that lies elsewhere than where the regular backup saves the volumes.
func RestoreStackParts(p StackParts) ([]string, error) {
	out := []string{"way=" + p.Way}
	for _, f := range p.Folders {
		out = append(out, "folder="+f)
	}
	for _, v := range p.Volumes {
		if v.Mountpoint != volumeData(v.Name) {
			return nil, Refusef("the volume %s lies at %s, which the regular backup does not save; only volumes in %s can be restored", v.Name, v.Mountpoint, dockerVolumes)
		}
		out = append(out, "volume="+v.Name)
	}
	for _, d := range p.Dumps {
		out = append(out, "dump="+d.Kind+"/"+d.Service+"/"+d.File)
	}
	if p.Anonymous {
		out = append(out, "anonymous=yes")
	}
	return out, nil
}

// stackParts are the parts of the restore of a stack.
type stackParts struct {
	way     string
	folders []string
	volumes []string
	dumps   []StackDump
	// anonymous says the stack uses anonymous volumes, which are not restored.
	anonymous bool
}

// dests are the places the restore empties and fills: the folders, then the folders of the volumes.
func (p stackParts) dests() []string {
	out := slices.Clone(p.folders)
	for _, v := range p.volumes {
		out = append(out, volumeData(v))
	}
	return out
}

// dumpFile is the file of the dump of d in the state folder of the deploy service, as the snapshot holds it.
func dumpFile(stack string, d StackDump) string {
	return path.Join(DeployDumpDir, stack, d.File)
}

// stageDir is the folder the restore leaves the dumps of stack in for the deploy service.
func stageDir(stack string) string { return path.Join(DeployStageDir, stack) }

// parseStackParts checks the parts lexically. A folder is absolute and clean, at least two levels deep, in no
// system or locked place and not among the folders of qhost or Docker; the deploy service names it at capture.
func parseStackParts(args []string) (stackParts, error) {
	var p stackParts
	if len(args) == 0 || !strings.HasPrefix(args[0], "way=") {
		return p, Argf("%s takes the way the stack saves its database first, as way=<way>", ActionBackupRestoreStack)
	}
	p.way = strings.TrimPrefix(args[0], "way=")
	if !slices.Contains([]string{wayDump, wayCommand, wayStop, wayFiles}, p.way) {
		return p, Argf("the way %s is not one of dump, command, stop and files", p.way)
	}
	seen := map[string]bool{}
	for _, a := range args[1:] {
		if seen[a] {
			return p, Argf("%s is named twice", a)
		}
		seen[a] = true
		if err := p.add(a); err != nil {
			return p, err
		}
	}
	if len(p.folders)+len(p.volumes)+len(p.dumps) == 0 {
		return p, Refusef("the stack has no data folder, no volume and no dump of a database to restore")
	}
	return p, nil
}

// add takes one part after the way: folder=, volume= or dump=.
func (p *stackParts) add(a string) error {
	kind, value, _ := strings.Cut(a, "=")
	switch kind {
	case "folder":
		if err := checkStackFolder(value); err != nil {
			return err
		}
		p.folders = append(p.folders, value)
	case "volume":
		if !volumeName.MatchString(value) {
			return Argf("%s is not the name of a Docker volume", value)
		}
		p.volumes = append(p.volumes, value)
	case "anonymous":
		if value != "yes" || p.anonymous {
			return Argf("%s is not anonymous=yes once", a)
		}
		p.anonymous = true
	case "dump":
		f := strings.Split(value, "/")
		if p.way != wayDump || len(f) != 3 || !restoreKind.MatchString(f[0]) || !restoreService.MatchString(f[1]) || !restoreDumpFile.MatchString(f[2]) ||
			slices.ContainsFunc(p.dumps, func(d StackDump) bool { return d.Service == f[1] }) {
			return Argf("dump=%s does not name a database by its kind, Compose service and file once, as way=dump allows", value)
		}
		p.dumps = append(p.dumps, StackDump{Kind: f[0], Service: f[1], File: f[2]})
	default:
		return Argf("%s is not one of folder=, volume=, dump= and anonymous=", a)
	}
	return nil
}

func checkStackFolder(dir string) error {
	if err := checkRestorePath(dir); err != nil {
		return err
	}
	switch {
	case strings.Count(dir, "/") < 2 || IsSystemPath(dir):
		return Refusef("%s is no data folder of a stack: it is a system folder or a folder right below /", dir)
	case lockedReason(dir) != "":
		return Refusef("%s is locked: %s", dir, lockedReason(dir))
	}
	for _, own := range []string{deployStateDir, dockerVolumes, "/var/lib/qhost", "/var/lib/qhost-host"} {
		if lexicallyUnder(own, dir) || lexicallyUnder(dir, own) {
			return Refusef("%s is no data folder of a stack: it lies in or above %s", dir, own)
		}
	}
	return nil
}

// stackSource is where the data of a stack restore comes from: a snapshot of a target or an archive file.
type stackSource struct {
	// from names it in the sentence, first says how the paths of the stack are brought into the private folder.
	from  string
	first func(what string) string
	// extract is the command that brings the paths into the private folder; check runs at capture and refuses a source
	// that is gone or lacks a path.
	extract func(paths []string) Command
	check   func(paths []string) error
}

func planBackupRestoreStack(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreStack, args)
	if err != nil {
		return Plan{}, err
	}
	src := stackSource{
		from: fmt.Sprintf("the snapshot %s of the backup target %s at %s", snapshot, name, t.Repository()),
		first: func(what string) string {
			return fmt.Sprintf("The %s first restores %s into the private folder %s and reads them again against the repository, and qhost checks that each is there",
				t.Program(), what, RestoreStage)
		},
		extract: func(paths []string) Command {
			return Command{Argv: backuptarget.UnitArgv(name, t, "restore", func(r backuptarget.Repo) []string { return r.Extract(snapshot, RestoreStage, paths...) })}
		},
		check: func([]string) error { return requireListedTarget(name) },
	}
	return planStackRestore(ActionBackupRestoreStack, src, args[2:])
}

// planStackRestore plans the restore of a stack from a source; args are the name of the stack and its parts.
func planStackRestore(action string, src stackSource, args []string) (Plan, error) {
	if len(args) < 2 || !restoreStack.MatchString(args[0]) {
		return Plan{}, Argf("%s takes the source, the name of a stack and the parts the deploy service names", action)
	}
	stack, want := args[0], args[1:]
	p, err := parseStackParts(want)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence:      stackRestoreSentence(src, stack, p),
		Commands:      restoreStackCommands(src, stack, p),
		NotReversible: "the data of the stack that is replaced is not kept",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := src.check(restoredPaths(stack, p)); err != nil {
				return nil, err
			}
			now, err := stackRestore.Parts(ctx, stack)
			if err != nil {
				return nil, Refusef("the deploy service of the system engine cannot name the parts of the stack %s: %v; "+
					"only a stack of the system engine can be restored this way, the folders of another with 'qhost backup restore'", stack, err)
			}
			have, err := RestoreStackParts(now)
			if err != nil {
				return nil, err
			}
			if !slices.Equal(have, want) {
				return nil, Refusef("the folders, volumes or databases of the stack %s are not those shown any more; show the restore again", stack)
			}
			return nil, checkStackDests(p.dests())
		},
	}, nil
}

// restoredPaths are the paths a restore of the stack brings out of the source: its places and the files of its dumps.
func restoredPaths(stack string, p stackParts) []string {
	paths := p.dests()
	for _, d := range p.dumps {
		paths = append(paths, dumpFile(stack, d))
	}
	return paths
}

// checkStackDests refuses a place that is or leads through a link, or is no folder.
func checkStackDests(dests []string) error {
	for _, d := range dests {
		if err := checkRestoreParents([]restoreItem{{Dest: d}}); err != nil {
			return err
		}
		if info, err := os.Lstat(d); err == nil && !info.IsDir() {
			return Refusef("%s is a link or no folder; nothing was changed", d)
		}
	}
	return nil
}

func stackRestoreSentence(src stackSource, stack string, p stackParts) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Restore the stack %s from %s. ", stack, src.from)
	what := slices.Clone(p.folders)
	for _, v := range p.volumes {
		what = append(what, "the volume "+v+" ("+volumeData(v)+")")
	}
	if len(p.dumps) > 0 {
		what = append(what, "the dumps of its databases")
	}
	fmt.Fprintf(&b, "%s. Only then does the deploy service stop the stack", src.first(strings.Join(what, ", ")))
	if len(p.dests()) > 0 {
		b.WriteString(", and qhost empties each of these folders and copies the content of the snapshot into it with owner and mode (cp -a); " +
			"what is in them now is not kept")
	}
	b.WriteString(". ")
	if p.anonymous {
		b.WriteString("The stack also keeps data in anonymous volumes, whose names change with their containers; they are not restored. ")
	}
	switch {
	case len(p.dumps) > 0:
		var dbs []string
		for _, d := range p.dumps {
			dbs = append(dbs, d.Kind+" in "+d.Service)
		}
		fmt.Fprintf(&b, "Then the deploy service starts each database container alone and loads its dump from the snapshot with the tool of "+
			"its image and the credentials of the container: %s. PostgreSQL first drops its databases and schemas, MariaDB and MySQL "+
			"replace each table, MongoDB each collection, and Redis gets its data file back and ends without a save; a Redis that keeps "+
			"an append-only file loads that file, which comes back with its folder. ", strings.Join(dbs, ", "))
	case p.way == wayCommand:
		b.WriteString("The stack saves its database with its own command, so there is no dump to load: the folders and volumes bring its data back. ")
	case p.way == wayStop:
		b.WriteString("The stack is stopped for its backup, so there is no dump to load: the folders and volumes bring its data back. ")
	case p.way == wayDump:
		b.WriteString("No database container of the stack has a dump to load: the folders and volumes bring its data back. ")
	default:
		b.WriteString("qhost knows no database of the stack by its image, so there is no dump to load: the folders and volumes bring its data back. ")
	}
	b.WriteString("Last the deploy service starts the stack and checks it. If a step after the stop fails, the stack stays stopped, " +
		"so that it never runs on data that is only partly restored.")
	return b.String()
}

// restoreStackCommands extract and check everything before the stack stops; only then are the places emptied and
// filled, the dumps loaded and the stack started.
func restoreStackCommands(src stackSource, stack string, p stackParts) []Command {
	paths := restoredPaths(stack, p)
	cmds := []Command{
		{Argv: []string{"rm", "-rf", "--", RestoreStage}},
		{Argv: []string{"mkdir", "-p", "-m", "0700", "--", RestoreStage}},
		src.extract(paths),
	}
	for _, x := range paths {
		// The tools report success for a path that is not in the snapshot, so each one is looked for.
		cmds = append(cmds, Command{Argv: []string{"find", RestoreStage + x, "-maxdepth", "0"}})
	}
	stage := stageDir(stack)
	if len(p.dumps) > 0 {
		cmds = append(cmds, Command{Argv: []string{"rm", "-rf", "--", stage}}, Command{Argv: []string{"mkdir", "-p", "-m", "0700", "--", stage}})
		for _, d := range p.dumps {
			cmds = append(cmds, Command{Argv: []string{"cp", "--", RestoreStage + dumpFile(stack, d), path.Join(stage, d.File)}})
		}
	}
	cmds = append(cmds, Command{Argv: []string{stepStackRestoreStop, stack}, Builtin: true})
	for _, d := range p.dests() {
		cmds = append(cmds, Command{Argv: []string{stepStackRestoreData, stack, d}, Builtin: true})
	}
	for _, d := range p.dumps {
		cmds = append(cmds, Command{Argv: []string{stepStackDumpLoad, stack, d.Service}, Builtin: true})
	}
	cmds = append(cmds, Command{Argv: []string{stepStackRestoreStart, stack}, Builtin: true})
	if len(p.dumps) > 0 {
		cmds = append(cmds, Command{Argv: []string{"rm", "-rf", "--", stage}})
	}
	return append(cmds, Command{Argv: []string{"rm", "-rf", "--", RestoreStage}})
}

func runStackRestoreStep(c Command) error {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	if len(c.Argv) < 2 || !restoreStack.MatchString(c.Argv[1]) {
		return bad
	}
	stack := c.Argv[1]
	switch {
	case c.Argv[0] == stepStackRestoreStop && len(c.Argv) == 2:
		ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
		defer cancel()
		return stackRestore.Stop(ctx, stack)
	case c.Argv[0] == stepStackRestoreData && len(c.Argv) == 3 && checkCleanPath(c.Argv[2]) == nil:
		ctx, cancel := context.WithTimeout(context.Background(), stackDataTimeout)
		defer cancel()
		return haltAfter(stack, replaceStackData(ctx, RestoreStage+c.Argv[2], c.Argv[2]))
	case c.Argv[0] == stepStackDumpLoad && len(c.Argv) == 3 && restoreService.MatchString(c.Argv[2]):
		ctx, cancel := context.WithTimeout(context.Background(), stackLoadTimeout)
		defer cancel()
		return haltAfter(stack, stackRestore.LoadDump(ctx, stack, c.Argv[2]))
	case c.Argv[0] == stepStackRestoreStart && len(c.Argv) == 2:
		ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
		defer cancel()
		if err := stackRestore.Start(ctx, stack); err != nil {
			return haltAfter(stack, fmt.Errorf("the stack did not start or its check failed after the restore: %w", err))
		}
		return nil
	}
	return bad
}

// haltAfter stops the stack again after err, which a step after the stop met, and says that it stays stopped.
func haltAfter(stack string, err error) error {
	if err == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
	defer cancel()
	if serr := stackRestore.Stop(ctx, stack); serr != nil {
		return fmt.Errorf("%w; the stack %s could not be stopped again either (%v): stop it with 'sudo qhost stack stop %s' "+
			"before it runs on data that may be only partly restored", err, stack, serr, stack)
	}
	return fmt.Errorf("%w; the stack %s stays stopped, since its data may be only partly restored: fix the cause and restore it again, "+
		"or start it as it is with 'sudo qhost stack start %s'", err, stack, stack)
}

// replaceStackData empties dest and copies the folder src into it with owner and mode. dest must not be or lead
// through a link; a missing dest is created.
func replaceStackData(ctx context.Context, src, dest string) error {
	if info, err := os.Lstat(src); err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a folder of the snapshot", dest)
	}
	if err := checkStackDests([]string{dest}); err != nil {
		return err
	}
	switch _, err := os.Lstat(dest); {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return err
		}
	case err != nil:
		return err
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dest, e.Name())); err != nil {
			return fmt.Errorf("empty %s: %w", dest, err)
		}
	}
	if out, err := exec.CommandContext(ctx, "cp", "-a", "-T", "--", src, dest).CombinedOutput(); err != nil {
		return fmt.Errorf("copy %s into %s: %v: %s", src, dest, err, strings.TrimSpace(string(out)))
	}
	return nil
}
