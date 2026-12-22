package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// ActionBackupRestoreStack brings a stack back from a snapshot: <target> <snapshot> <stack>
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

	stepStackRestoreStop   = "stack-restore-stop"
	stepStackRestoreCreate = "stack-restore-create"
	stepStackRestoreData   = "stack-restore-data"
	stepStackDumpLoad      = "stack-dump-load"
	stepStackRestoreStart  = "stack-restore-start"
	stepStackRestoreFirst  = "stack-restore-first-run"

	// stackDataTimeout bounds the copy of one folder or volume, stackCallTimeout a stop or start of the stack and
	// stackLoadTimeout the load of one dump. stackCreateTimeout bounds the creation of a stack, which may pull its images;
	// its first run has a limit of its own, below stackDataTimeout.
	stackDataTimeout   = 6 * time.Hour
	stackCallTimeout   = 15 * time.Minute
	stackLoadTimeout   = 2*time.Hour + time.Minute
	stackCreateTimeout = time.Hour + time.Minute

	// The ways a stack has its database saved, the DumpWay values of the deploy service.
	wayDump    = "dump"
	wayCommand = "command"
	wayStop    = "stop"
	wayFiles   = "files"
)

// StackRestore is what the restore of a stack asks of the deploy service of its engine: engine is empty for the system
// engine, else rootless:<user>.
type StackRestore interface {
	// Parts names the parts of the stack. Those of a rootless engine come with IDs the system gives its user, checked
	// against the host and not taken from the deploy service alone.
	Parts(ctx context.Context, engine, stack string) (StackParts, error)
	// Stop stops the stack and keeps it stopped until Start; Start starts it and checks it.
	Stop(ctx context.Context, engine, stack string) error
	Start(ctx context.Context, engine, stack string) error
	// Create makes the containers, networks and volumes the stopped stack lacks, starts none and answers its volumes.
	Create(ctx context.Context, engine, stack string) ([]StackVolume, error)
	// FirstRun starts the first run of a stack that was never deployed and waits for its end.
	FirstRun(ctx context.Context, engine, stack string) error
	// LoadDump loads the dump left in the state folder of the service into the database container of service.
	LoadDump(ctx context.Context, engine, stack, service string) error
}

type noStackRestore struct{}

func (noStackRestore) Parts(context.Context, string, string) (StackParts, error) {
	return StackParts{}, errNoStackService
}
func (noStackRestore) Stop(context.Context, string, string) error     { return errNoStackService }
func (noStackRestore) Start(context.Context, string, string) error    { return errNoStackService }
func (noStackRestore) FirstRun(context.Context, string, string) error { return errNoStackService }
func (noStackRestore) Create(context.Context, string, string) ([]StackVolume, error) {
	return nil, errNoStackService
}
func (noStackRestore) LoadDump(context.Context, string, string, string) error {
	return errNoStackService
}

var stackRestore StackRestore = noStackRestore{}

// SetStackRestore connects the restore of a stack to the deploy service; the command line does it at start.
func SetStackRestore(s StackRestore) { stackRestore = s }

// stackSource is where the data of a stack restore comes from: a snapshot of a target or an archive file.
type stackSource struct {
	// from names it in the sentence, first says how the paths of the stack are brought into the private folder.
	from  string
	first func(what string) string
	// extract is the command that brings the paths into the private folder; check runs at capture and refuses a source
	// that is gone or lacks a path. owners keeps the numbers of the owners and the ACLs exactly as the old host had them.
	extract func(paths []string, owners bool) Command
	check   func(paths []string) error
	// numeric is owners for the system engine; foreign, when set, finds it out at capture.
	numeric bool
	foreign func(ctx context.Context) (bool, error)
	notice  func() string
	// files reads what the source says about the host it comes from, for a stack of a rootless engine.
	files func(ctx context.Context) (originFiles, error)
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
		extract: func(paths []string, owners bool) Command {
			return Command{Argv: backuptarget.UnitArgv(name, t, "restore", func(r backuptarget.Repo) []string {
				r.NumericIDs = owners
				return r.Extract(snapshot, RestoreStage, paths...)
			})}
		},
		check: func([]string) error { return requireListedTarget(name) },
		files: func(ctx context.Context) (originFiles, error) {
			if _, err := sourceOutput(ctx, backuptarget.StopArgv(jobBrowse)); err != nil {
				return originFiles{}, because("end the reading of a run that was cut off", err)
			}
			return snapshotFiles(ctx, name, t, snapshot, jobBrowse)
		},
	}
	if t.Program() == backuptarget.ToolBorg {
		src.foreign = func(ctx context.Context) (bool, error) { return fromAnotherHost(ctx, src.files) }
	}
	src.notice = func() string { return movedAccountsNote(name, snapshot) }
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
	if p.rootless() {
		return planRootlessRestore(src, stack, p, want), nil
	}
	return Plan{
		Sentence:      stackRestoreSentence(src, stack, p),
		Commands:      restoreStackCommands(src, stack, p),
		NotReversible: "the data of the stack that is replaced is not kept",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := src.check(restoredPaths(stack, p)); err != nil {
				return nil, err
			}
			if err := requireStackParts(ctx, stack, p, want); err != nil || src.foreign == nil {
				return nil, err
			}
			src.numeric, err = src.foreign(ctx)
			return nil, err
		},
		Resolve: func(context.Context) ([]Command, error) { return restoreStackCommands(src, stack, p), nil },
		Notice:  src.notice,
	}, nil
}

// requireStackParts asks the deploy service of the engine again and refuses parts that are not the ones of the arguments.
func requireStackParts(ctx context.Context, stack string, p stackParts, want []string) error {
	now, err := stackRestore.Parts(ctx, p.engine, stack)
	if err != nil {
		return Refusef("the deploy service of the %s engine cannot name the parts of the stack %s: %v", p.engineName(), stack, err)
	}
	have, err := RestoreStackParts(now)
	if err != nil {
		return err
	}
	if !slices.Equal(have, want) {
		return Refusef("the folders, volumes or databases of the stack %s are not those shown any more; show the restore again", stack)
	}
	return checkStackDests(p.dests())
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
		what = append(what, "the volume "+v+" ("+p.volumeData(v)+")")
	}
	if len(p.dumps) > 0 {
		what = append(what, "the dumps of its databases")
	}
	fmt.Fprintf(&b, "%s. Only then does the deploy service stop the stack", src.first(strings.Join(what, ", ")))
	if p.create {
		b.WriteString(" and create what this host lacks of it, its containers, networks and volumes, as its compose files describe them, " +
			"without starting anything")
		if len(p.missing) > 0 {
			b.WriteString(" (new volumes: " + strings.Join(p.missing, ", ") + ")")
		}
	}
	if len(p.dests()) > 0 {
		b.WriteString(", and qhost empties each of these folders and copies the content of the snapshot into it with owner and mode" + p.copied() + "; " +
			"what is in them now is not kept")
	}
	b.WriteString(". ")
	b.WriteString(p.ownersSentence())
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
	if p.first {
		b.WriteString("The stack was never deployed here, so last the deploy service starts its first run, which deploys the state its " +
			"source has now, and waits for its end. ")
	} else {
		b.WriteString("Last the deploy service starts the stack and checks it. ")
	}
	b.WriteString("If a step after the stop fails, the stack stays stopped, " +
		"so that it never runs on data that is only partly restored.")
	return b.String()
}

// restoreStackCommands extract and check everything before the stack stops; only then are the places emptied and
// filled, the dumps loaded and the stack started.
func restoreStackCommands(src stackSource, stack string, p stackParts) []Command {
	paths := restoredPaths(stack, p)
	cmds := append(freshStage(RestoreStage), src.extract(paths, src.numeric))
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
	if p.create {
		cmds = append(cmds, Command{Argv: append([]string{stepStackRestoreCreate, stack}, p.volumes...), Builtin: true})
	}
	for _, d := range p.dests() {
		cmds = append(cmds, Command{Argv: []string{stepStackRestoreData, stack, d}, Builtin: true})
	}
	for _, d := range p.dumps {
		cmds = append(cmds, Command{Argv: []string{stepStackDumpLoad, stack, d.Service}, Builtin: true})
	}
	start := stepStackRestoreStart
	if p.first {
		start = stepStackRestoreFirst
	}
	cmds = append(cmds, Command{Argv: []string{start, stack}, Builtin: true})
	if len(p.dumps) > 0 {
		cmds = append(cmds, Command{Argv: []string{"rm", "-rf", "--", stage}})
	}
	return append(cmds, Command{Argv: []string{"rm", "-rf", "--", RestoreStage}})
}
