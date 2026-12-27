package cli

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// restoreEngineNote is the part of the help about the engine, for a snapshot and for an archive file.
const restoreEngineNote = "The stack comes back into the engine it is bound to on this host: the system engine or the rootless engine of a user, " +
	"never from the one kind into the other. " + engineChoice + " chooses one when several engines have a stack of that name. On a new host first bind " +
	"the folder of the stack into the engine with 'qhost source add --stopped --engine'; without a rootless engine or its deploy service the error says how to set it up. " +
	"The files of a rootless engine belong to numbers of the range of its user, which differs between hosts, so every regular backup records " +
	"the range, the stacks and the folders of each rootless engine. The restore finds the old engine of the stack there, also under another user, and gives " +
	"each file, also the named entries of its ACLs, the number its owner has in the range here. All numbers are checked before the stack stops: one outside the old range, or " +
	"one the new range has no place for, is named with an example, and nothing is changed. A source of an earlier release has no record; it fits only the " +
	"engine on the host it comes from. The folders are written with the rights of that engine alone, not as root; setuid and setgid bits of files, file " +
	"capabilities, sockets and pipes are left out, and a device ends the restore."

const backupRestoreStackLong = "restore-stack runs the action backup.restore-stack as root and brings a stack back from a\n" +
	"snapshot of a target: its data folders and its own named volumes, as the deploy service names them (the backup\n" +
	"settings of the stack, else data/ and the data mounts that exist and the volumes the stack declares), and the dump\n" +
	"of each database the deploy service knows by its image. First the whole selection is extracted into a private folder,\n" +
	"read again against the repository and looked for; only then does the deploy service stop the stack, and each folder\n" +
	"and volume is emptied and filled from the snapshot with owner and mode, under SELinux\n" +
	"with the label of its place. Then each database container starts alone and\n" +
	"its dump is loaded with the tool of its image (psql, mariadb or mysql, mongorestore --drop, the data file of Redis),\n" +
	"with the credentials of the container, never on a command line. Last the deploy service starts the stack and checks\n" +
	"it. On a host that has no container of the stack or lacks one of its volumes the deploy service first creates them as the\n" +
	"compose files describe them, without starting anything, so the stack never runs without its data; a stack that was\n" +
	"never deployed then ends with its first run, after which its state counts as deployed. Bind its folder with\n" +
	"'qhost source add --stopped' before, so that no poll starts it. A stack that saves its database with its own command or a short stop has no dump: its folders and volumes bring\n" +
	"it back. Anonymous volumes are not restored, since their names change with their containers: a database that keeps its\n" +
	"data in one comes back through its dump, and the sentence says when the stack uses one. A stack without a data folder,\n" +
	"a volume and a dump is refused. If a step after the stop fails, the stack stays stopped and the error says why. The\n" +
	"sentence lists every folder, volume and database, then the command asks; --confirm skips the question.\n" +
	"Where nobody can answer, it changes nothing (exit code 2). The replaced data is not kept and the change cannot be undone. An agent cannot run it."

// restoreParts asks the deploy service of the engine of ctx (callStacksOf) what a restore of the stack puts back; tests replace it.
var restoreParts = func(ctx context.Context, stack string) (control.RestoreParts, error) {
	var res control.RestoreParts
	err := stackCall(ctx, client.CallTimeout, control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: stack}, &res)
	return res, err
}

// restoreStackParts are the parts of the restore of a stack (the arguments after its name), from what the deploy
// service of its engine names now.
func restoreStackParts(ctx context.Context, engine, stack string) ([]string, error) {
	p, err := stackRestore{}.Parts(ctx, engine, stack)
	var remote *control.Error
	if errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack {
		return nil, errors.New("no deploy service that was asked has the stack " + stack + ". " + restoreEngineHint())
	}
	if err != nil {
		return nil, err
	}
	return hostchange.RestoreStackParts(p)
}

// restoreStackArgs are the arguments of the action backup.restore-stack for the stack.
func restoreStackArgs(ctx context.Context, engine, target, snapshot, stack string) ([]string, error) {
	parts, err := restoreStackParts(ctx, engine, stack)
	if err != nil {
		return nil, err
	}
	return append([]string{target, snapshot, stack}, parts...), nil
}

// RestoreStackArgs implements tui.StackRestorePlanner. The engine the interface named for ctx has the stack; without
// one the system engine does.
func (b *engineBackend) RestoreStackArgs(ctx context.Context, target, snapshot, stack string) ([]string, error) {
	return restoreStackArgs(ctx, tui.EngineOf(ctx), target, snapshot, stack)
}

var _ tui.StackRestorePlanner = (*engineBackend)(nil)

func stackPartsOf(p control.RestoreParts) hostchange.StackParts {
	out := hostchange.StackParts{Way: p.Way, Folders: p.Folders, Anonymous: p.AnonymousVolumes, Create: p.Create, First: p.First}
	for _, v := range p.Volumes {
		out.Volumes = append(out.Volumes, hostchange.StackVolume(v))
	}
	for _, d := range p.Dumps {
		out.Dumps = append(out.Dumps, hostchange.StackDump{Service: d.Service, Kind: d.Kind, File: d.File})
	}
	return out
}

func newBackupRestoreStackCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var engine string
	cmd := &cobra.Command{
		Use:   "restore-stack <target> <snapshot> <stack>",
		Short: "Restore the data folders, volumes and database dumps of a stack from a snapshot, with a stop and start of the stack (needs root)",
		Long:  backupRestoreStackLong,
		Args:  cobra.ExactArgs(3),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("backup restore-stack"); err != nil {
				return err
			}
			parts, err := partsOfRestore(c, engine, args[2])
			if err != nil {
				return err
			}
			return runBackupAction(c, program, secrets, gate, hostChange{args: slices.Concat([]string{hostchange.ActionBackupRestoreStack}, args, parts),
				question: "Stop the stack " + args[2] + " and replace its data with the snapshot " + args[1] + "?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	addEngineFlag(cmd, &engine, stackEngineUsage, restoreEngineNote)
	return cmd
}

// partsOfRestore finds the engine of the stack and names the parts of its restore.
func partsOfRestore(c *cobra.Command, engine, stack string) ([]string, error) {
	t, err := folders.locate(c.Context(), c.ErrOrStderr(), engine, stackItem(stack))
	var f *cli.Failure
	if errors.As(err, &f) && f.Code == output.CodeNotFound {
		f.NextStep = restoreEngineHint()
	}
	if err != nil {
		return nil, err
	}
	id := ""
	if t.inst != nil {
		id = t.id()
	}
	parts, err := restoreStackParts(c.Context(), id, stack)
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err,
			NextStep: "Check the stack with 'qhost stack list' and the deploy service with 'qhost status'; nothing was changed."}
	}
	return parts, nil
}

// restoreEngineHint says how a stack gets an engine on this host, and which rootless engines it can have.
func restoreEngineHint() string {
	return "Bind the folder of the stack first with 'sudo qhost source add <folder> --stopped'; a stack that ran in a rootless engine needs one here too: add --engine " +
		rootlessPrefix + "<user>. " + rootlessEngineHint()
}

// rootlessEngineHint names the rootless engines of this host and how one gets a deploy service.
func rootlessEngineHint() string {
	hint := ""
	has := map[string]bool{}
	var ready, missing []string
	list, err := folders.instances()
	for _, i := range list {
		has[i.User()] = true
		ready = append(ready, rootlessPrefix+i.User())
	}
	users, uerr := deploySetup.host.RootlessUsers()
	for _, u := range users {
		if !has[u] {
			missing = append(missing, u)
		}
	}
	if len(ready) > 0 {
		hint += "Rootless engines with a deploy service: " + strings.Join(ready, ", ") + ". "
	}
	if len(missing) > 0 {
		hint += "The rootless engine of " + strings.Join(missing, ", ") + " has no deploy service yet: set it up with 'sudo qhost deploy-service setup --rootless <user>'. "
	}
	if len(ready)+len(missing) == 0 && err == nil && uerr == nil {
		hint += "This host has no rootless engine: set up rootless Docker for a user as its documentation describes, then run 'sudo qhost deploy-service setup --rootless <user>'. "
	}
	return strings.TrimSpace(hint)
}

// stackRestore lets the restore of a stack reach the deploy service of its engine.
type stackRestore struct{}

func init() {
	hostchange.SetStackRestore(stackRestore{})
	hostchange.SetRestoreLabels(selinux.Host{})
}

// at is ctx for the calls to the deploy service of the engine, which is empty for the system engine.
func (stackRestore) at(ctx context.Context, engine string) (context.Context, engineTarget, error) {
	if engine == "" {
		return ctx, engineTarget{}, nil
	}
	t, err := folders.namedEngine(engine)
	return callStacksOf(ctx, t), t, err
}

func (s stackRestore) Parts(ctx context.Context, engine, stack string) (hostchange.StackParts, error) {
	ctx, t, err := s.at(ctx, engine)
	if err != nil {
		return hostchange.StackParts{}, err
	}
	p, err := restoreParts(ctx, stack)
	if err != nil {
		return hostchange.StackParts{}, err
	}
	out := stackPartsOf(p)
	if t.inst != nil {
		out.Rootless, err = rootlessEngineOf(ctx, t, stack)
	}
	return out, err
}

// rootlessEngineOf asks the deploy service of the rootless engine t where it keeps what the stack has, and checks the
// IDs it names against those the system gives its user.
func rootlessEngineOf(ctx context.Context, t engineTarget, stack string) (*hostchange.RootlessEngine, error) {
	e, err := engineRecord(ctx, t)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(e.Stacks, func(s backuprun.EngineStack) bool { return s.Name == stack })
	if i < 0 {
		return nil, control.NewError(control.CodeNoSuchStack, "the deploy service does not name the folder of the stack "+stack)
	}
	return &hostchange.RootlessEngine{User: e.User, StackDir: e.Stacks[i].Dir, Volumes: e.Volumes, IDs: e.Namespace}, nil
}

// Stop stops the stack, which then gets no runs until it is started; it waits for a run that is active.
func (s stackRestore) Stop(ctx context.Context, engine, stack string) error {
	return s.act(ctx, engine, stack, control.StackStopCommand)
}

// Start starts the stack and checks it, as 'qhost stack start' does.
func (s stackRestore) Start(ctx context.Context, engine, stack string) error {
	return s.act(ctx, engine, stack, control.StackStartCommand)
}

func (s stackRestore) act(ctx context.Context, engine, stack, command string) error {
	ctx, _, err := s.at(ctx, engine)
	if err != nil {
		return err
	}
	return whenReady(ctx, func() error {
		return stackCall(ctx, control.StackActionTimeout, command, control.StackActionArgs{Stack: stack}, &control.StackActionResult{})
	})
}

func (s stackRestore) Create(ctx context.Context, engine, stack string) ([]hostchange.StackVolume, error) {
	ctx, _, err := s.at(ctx, engine)
	if err != nil {
		return nil, err
	}
	var res control.RestoreCreated
	err = whenReady(ctx, func() error {
		return stackCall(ctx, control.RestoreCreateTimeout, control.BackupRestoreCreateCommand, control.RestorePartsArgs{Stack: stack}, &res)
	})
	return stackPartsOf(control.RestoreParts{Volumes: res.Volumes}).Volumes, err
}

// FirstRun starts the first run as the import of a stack does. A run whose HTTP check did not answer counts as started.
func (s stackRestore) FirstRun(ctx context.Context, engine, stack string) error {
	ctx, _, err := s.at(ctx, engine)
	if err != nil {
		return err
	}
	_, err = stackImporter{}.Start(ctx, stack)
	return err
}

func (s stackRestore) LoadDump(ctx context.Context, engine, stack, service string) error {
	ctx, _, err := s.at(ctx, engine)
	if err != nil {
		return err
	}
	return stackCall(ctx, control.DumpLoadTimeout, control.BackupDumpLoadCommand, control.DumpLoadArgs{Stack: stack, Service: service}, &control.DumpLoadArgs{})
}
