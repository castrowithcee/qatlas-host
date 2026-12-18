package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

const backupRestoreStackLong = "restore-stack runs the action backup.restore-stack as root and brings a stack of the system engine back from a\n" +
	"snapshot of a target: its data folders and its own named volumes, as the deploy service names them (the backup\n" +
	"settings of the stack, else data/ and the data mounts that exist and the volumes the stack declares), and the dump\n" +
	"of each database the deploy service knows by its image. First the whole selection is extracted into a private folder,\n" +
	"read again against the repository and looked for; only then does the deploy service stop the stack, and each folder\n" +
	"and volume is emptied and filled from the snapshot with owner and mode. Then each database container starts alone and\n" +
	"its dump is loaded with the tool of its image (psql, mariadb or mysql, mongorestore --drop, the data file of Redis),\n" +
	"with the credentials of the container, never on a command line. Last the deploy service starts the stack and checks\n" +
	"it. On a host that has no container of the stack or lacks one of its volumes the deploy service first creates them as the\n" +
	"compose files describe them, without starting anything, so the stack never runs without its data; a stack that was\n" +
	"never deployed then ends with its first run, after which its state counts as deployed. Bind its folder with\n" +
	"'qhost source add --stopped' before, so that no poll starts it. A stack that saves its database with its own command or a short stop has no dump: its folders and volumes bring\n" +
	"it back. Anonymous volumes are not restored, since their names change with their containers: a database that keeps its\n" +
	"data in one comes back through its dump, and the sentence says when the stack uses one. A stack without a data folder,\n" +
	"a volume and a dump is refused. If a step after the stop fails, the stack stays stopped and the error says why. The\n" +
	"sentence lists every folder, volume and database; without --confirm the command stops there with exit code 2 and\n" +
	"changes nothing. The replaced data is not kept and the change cannot be undone. A stack of a rootless engine is\n" +
	"refused; restore its folders with 'qhost backup restore'. An agent cannot run it."

// restoreParts asks the deploy service of the system engine what a restore of the stack puts back; tests replace it.
var restoreParts = func(ctx context.Context, stack string) (control.RestoreParts, error) {
	var res control.RestoreParts
	err := stackCall(ctx, client.CallTimeout, control.BackupRestorePartsCommand, control.RestorePartsArgs{Stack: stack}, &res)
	return res, err
}

// restoreStackParts are the parts of the restore of a stack (the arguments after its name), from what the deploy
// service of the system engine names now.
func restoreStackParts(ctx context.Context, stack string) ([]string, error) {
	p, err := restoreParts(ctx, stack)
	var remote *control.Error
	if errors.As(err, &remote) && remote.Code == control.CodeNoSuchStack {
		return nil, fmt.Errorf("the deploy service of the system engine has no stack %s; a stack of a rootless engine is restored "+
			"with 'qhost backup restore' and the paths of its folders", stack)
	}
	if err != nil {
		return nil, err
	}
	return hostchange.RestoreStackParts(stackPartsOf(p))
}

// restoreStackArgs are the arguments of the action backup.restore-stack for the stack.
func restoreStackArgs(ctx context.Context, target, snapshot, stack string) ([]string, error) {
	parts, err := restoreStackParts(ctx, stack)
	if err != nil {
		return nil, err
	}
	return append([]string{target, snapshot, stack}, parts...), nil
}

// RestoreStackArgs implements tui.StackRestorePlanner.
func (b *engineBackend) RestoreStackArgs(ctx context.Context, target, snapshot, stack string) ([]string, error) {
	return restoreStackArgs(ctx, target, snapshot, stack)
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
	cmd := &cobra.Command{
		Use:   "restore-stack <target> <snapshot> <stack>",
		Short: "Restore the data folders, volumes and database dumps of a stack from a snapshot, with a stop and start of the stack (needs root)",
		Long:  backupRestoreStackLong,
		Args:  cobra.ExactArgs(3),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("backup restore-stack"); err != nil {
				return err
			}
			full, err := restoreStackArgs(c.Context(), args[0], args[1], args[2])
			if err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err,
					NextStep: "Check the stack with 'qhost stack list' and the deploy service with 'qhost status'; nothing was changed."}
			}
			return runBackupAction(c, program, secrets, gate, hostchange.ActionBackupRestoreStack, full, changeRun{live: c.ErrOrStderr()})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// stackRestore lets the restore of a stack reach the deploy service of the system engine.
type stackRestore struct{}

func init() { hostchange.SetStackRestore(stackRestore{}) }

func (stackRestore) Parts(ctx context.Context, stack string) (hostchange.StackParts, error) {
	p, err := restoreParts(ctx, stack)
	return stackPartsOf(p), err
}

// Stop stops the stack, which then gets no runs until it is started; it waits for a run that is active.
func (stackRestore) Stop(ctx context.Context, stack string) error {
	return whenReady(ctx, func() error {
		return stackCall(ctx, control.StackActionTimeout, control.StackStopCommand, control.StackActionArgs{Stack: stack}, &control.StackActionResult{})
	})
}

// Start starts the stack and checks it, as 'qhost stack start' does.
func (stackRestore) Start(ctx context.Context, stack string) error {
	return whenReady(ctx, func() error {
		return stackCall(ctx, control.StackActionTimeout, control.StackStartCommand, control.StackActionArgs{Stack: stack}, &control.StackActionResult{})
	})
}

func (stackRestore) Create(ctx context.Context, stack string) ([]hostchange.StackVolume, error) {
	var res control.RestoreCreated
	err := whenReady(ctx, func() error {
		return stackCall(ctx, control.RestoreCreateTimeout, control.BackupRestoreCreateCommand, control.RestorePartsArgs{Stack: stack}, &res)
	})
	return stackPartsOf(control.RestoreParts{Volumes: res.Volumes}).Volumes, err
}

// FirstRun starts the first run as the import of a stack does. A run whose HTTP check did not answer counts as started.
func (stackRestore) FirstRun(ctx context.Context, stack string) error {
	_, err := stackImporter{}.Start(ctx, stack)
	return err
}

func (stackRestore) LoadDump(ctx context.Context, stack, service string) error {
	return stackCall(ctx, control.DumpLoadTimeout, control.BackupDumpLoadCommand, control.DumpLoadArgs{Stack: stack, Service: service}, &control.DumpLoadArgs{})
}
