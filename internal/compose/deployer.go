package compose

import (
	"context"
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Backups saves and restores the data of a stack around a run; the backup package provides it.
type Backups interface {
	// Create backs up the stopped stack, whose data belongs to commit, and returns the backup's id.
	Create(ctx context.Context, st stacks.Stack, commit string, log Logger) (string, error)
	// Restore puts the data of backup id back into the stopped stack and leaves it stopped.
	Restore(ctx context.Context, st stacks.Stack, id string, log Logger) error
	// Exists tells whether the stack has the complete backup id.
	Exists(st stacks.Stack, id string) (bool, error)
}

// Deployer implements engine.Deployer with Docker Compose and, when Backups is set, the stack's backup rules.
type Deployer struct {
	Exec    *Executor
	Checker *Checker
	// Backups is nil when the service cannot back up: every stack then runs as one without backup rules.
	Backups Backups
	// Space, when set, looks at the space for a backup before a run; see engine.BackupSpaceChecker.
	Space func(ctx context.Context, st stacks.Stack, backup bool) string
	// HostBackupOff tells whether the host switched backups off for all stacks; nil means it did not. It is
	// read at every run, so a change of the host setting needs no restart.
	HostBackupOff func() bool
}

var (
	_ engine.Deployer           = (*Deployer)(nil)
	_ engine.BackupChecker      = (*Deployer)(nil)
	_ engine.BackupPlanner      = (*Deployer)(nil)
	_ engine.BackupRuler        = (*Deployer)(nil)
	_ engine.ImageFingerprinter = (*Deployer)(nil)
	_ engine.BackupSpaceChecker = (*Deployer)(nil)
	_ engine.FailureDiagnoser   = (*Deployer)(nil)
)

// New returns the production deployer: docker through os/exec with ProductionEnv for the state directory and
// the engine at socket (DefaultDockerSocket when empty), real clock.
func New(backups Backups, stateDir, socket string) *Deployer {
	x := &Executor{Runner: &ExecRunner{}, Env: ProductionEnv(os.Getenv, stateDir, socket), Joins: appnet.Open(stateDir)}
	k := &Checker{Exec: x}
	if socket == "" {
		socket = DefaultDockerSocket
	}
	// Without a client the check keeps its plain deadline.
	if c, err := docker.New(docker.Options{Socket: socket}); err == nil {
		k.Inspect, k.Containers = c, c
	}
	return &Deployer{Exec: x, Checker: k, Backups: backups}
}

// Stop implements engine.Deployer.
func (d *Deployer) Stop(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	return d.Exec.Stop(ctx, st, log)
}

// ProjectDown and ProjectUp take a Compose project that is no stack down, volumes kept, and up again.
func (d *Deployer) ProjectDown(ctx context.Context, st stacks.Stack, log Logger) error {
	return d.Exec.Down(ctx, st, log)
}

func (d *Deployer) ProjectUp(ctx context.Context, st stacks.Stack, log Logger) error {
	x := *d.Exec
	x.ProxyDir = "" // it comes back as it was, so its labels join it to nothing
	return x.Up(ctx, st, log)
}

// Backup implements engine.Deployer; a stack without effective backup rules is engine.ErrNoBackup.
func (d *Deployer) Backup(ctx context.Context, st stacks.Stack, deployed string, log *engine.Log) (string, error) {
	if !d.WillBackup(st) {
		return "", engine.ErrNoBackup
	}
	return d.Backups.Create(ctx, st, deployed, log)
}

// WillBackup implements engine.BackupPlanner.
func (d *Deployer) WillBackup(st stacks.Stack) bool {
	return d.Backups != nil && d.BackupRules(st) != nil
}

// BackupRules implements engine.BackupRuler.
func (d *Deployer) BackupRules(st stacks.Stack) *stacks.Backup {
	return stacks.EffectiveBackup(st, d.HostBackupOff != nil && d.HostBackupOff()).Rules
}

// BackupSpace implements engine.BackupSpaceChecker.
func (d *Deployer) BackupSpace(ctx context.Context, st stacks.Stack, backup bool) string {
	if d.Space == nil {
		return ""
	}
	return d.Space(ctx, st, backup)
}

// Pull implements engine.Deployer.
func (d *Deployer) Pull(ctx context.Context, st stacks.Stack, set map[string]string, log *engine.Log) error {
	return d.pull(ctx, st, set, log)
}

// PullImages pulls the images of the stack as its files name them.
func (d *Deployer) PullImages(ctx context.Context, st stacks.Stack, log Logger) error {
	return d.pull(ctx, st, nil, log)
}

func (d *Deployer) pull(ctx context.Context, st stacks.Stack, set map[string]string, log Logger) error {
	if err := d.Exec.PullVersions(ctx, st, set, log); err != nil {
		return err
	}
	return d.Exec.PullEnvImages(ctx, st, set, log)
}

// Up implements engine.Deployer. A rollout may recreate containers, so one that fails because existing containers hold a
// network that is gone creates them anew.
func (d *Deployer) Up(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	err := d.Exec.Up(ctx, st, log)
	if err == nil {
		return nil
	}
	cs, perr := d.Exec.Ps(ctx, st, log)
	if perr != nil {
		return err
	}
	if lost, lerr := d.Exec.lostNetwork(ctx, st, log, cs); lerr != nil || !lost {
		return err
	}
	log.Printf("a network of existing containers is gone, so they are created anew")
	return d.Exec.upWith(ctx, st, log, "--remove-orphans", "--force-recreate")
}

// Start implements engine.Deployer.
func (d *Deployer) Start(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	return d.Exec.Start(ctx, st, log)
}

// Restart implements engine.Deployer.
func (d *Deployer) Restart(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	return d.Exec.Restart(ctx, st, log)
}

// Check implements engine.Deployer.
func (d *Deployer) Check(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	if err := d.Checker.Check(ctx, st, log); err != nil {
		return fmt.Errorf("check failed: %w", err)
	}
	return nil
}

// Diagnose implements engine.FailureDiagnoser.
func (d *Deployer) Diagnose(ctx context.Context, st stacks.Stack, log *engine.Log) engine.Findings {
	return d.Exec.diagnose(ctx, st, log)
}

// DiagnoseContainer reads why one container failed; see Executor.diagnoseContainer.
func (d *Deployer) DiagnoseContainer(ctx context.Context, id, stackDir string) (engine.ContainerFinding, error) {
	return d.Exec.diagnoseContainer(ctx, id, stackDir)
}

// Restore implements engine.Deployer.
func (d *Deployer) Restore(ctx context.Context, st stacks.Stack, id string, log *engine.Log) error {
	if d.Backups == nil {
		return engine.ErrNoBackup
	}
	return d.Backups.Restore(ctx, st, id, log)
}

// HasBackup implements engine.BackupChecker; without Backups no backup exists.
func (d *Deployer) HasBackup(_ context.Context, st stacks.Stack, id string) (bool, error) {
	if d.Backups == nil {
		return false, nil
	}
	return d.Backups.Exists(st, id)
}

// ProxyNetworkExists tells whether the engine has the proxy network of st; see Executor.ProxyNetworkExists.
func (d *Deployer) ProxyNetworkExists(ctx context.Context, st stacks.Stack, log Logger) (bool, error) {
	return d.Exec.ProxyNetworkExists(ctx, st, log)
}

// RemoveProxyNetwork removes the proxy network of st when the engine has it; see Executor.RemoveProxyNetwork.
func (d *Deployer) RemoveProxyNetwork(ctx context.Context, st stacks.Stack, log Logger) (bool, string, error) {
	return d.Exec.RemoveProxyNetwork(ctx, st, log)
}
