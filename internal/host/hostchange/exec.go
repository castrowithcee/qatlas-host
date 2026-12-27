package hostchange

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
)

// Executor runs commands. Tests replace it.
type Executor interface {
	// Run runs the command and returns its combined output, which is used for error text only.
	Run(ctx context.Context, c Command) ([]byte, error)
}

// LiveExecutor is an Executor that can also stream the output of a command while it runs. The runner uses it for a
// plan that asks for live output when it has a writer; another Executor gets its output written after the run.
type LiveExecutor interface {
	Executor
	// RunLive runs the command and writes its standard output and standard error to w as they appear.
	RunLive(ctx context.Context, c Command, w io.Writer) error
}

// SystemExecutor runs the commands on the host with a fixed environment and the built-in steps itself.
type SystemExecutor struct{}

func (SystemExecutor) Run(ctx context.Context, c Command) ([]byte, error) {
	if err := validateCommand(c); err != nil {
		return nil, err
	}
	if c.Builtin {
		return runSystemBuiltin(ctx, c)
	}
	return systemCommand(ctx, c).CombinedOutput()
}

// RunLive streams the output of a program; a built-in step writes its output, if it has any, once it ends, or on its way
// to liveOf.
func (SystemExecutor) RunLive(ctx context.Context, c Command, w io.Writer) error {
	if err := validateCommand(c); err != nil {
		return err
	}
	if c.Builtin {
		out, err := runSystemBuiltin(context.WithValue(ctx, liveKey{}, w), c)
		if len(out) > 0 {
			_, _ = w.Write(out)
		}
		return err
	}
	cmd := systemCommand(ctx, c)
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

type liveKey struct{}

// liveOf is where a built-in step says how far it got; nobody reads it outside of RunLive.
func liveOf(ctx context.Context) io.Writer {
	if w, ok := ctx.Value(liveKey{}).(io.Writer); ok {
		return w
	}
	return io.Discard
}

// runSystemBuiltin runs a built-in step on the host; the reader steps of CrowdSec need the context for the vault, that of
// the backup keys for systemd-creds, and the steps of the devices and of the move of the hub return output.
func runSystemBuiltin(ctx context.Context, c Command) ([]byte, error) {
	if run := hostRestoreStep(c.Argv[0]); run != nil {
		return run(ctx, c)
	}
	switch c.Argv[0] {
	case stepCrowdSecReaderAdd, stepCrowdSecReaderDelete:
		return nil, runCrowdSecStep(ctx, c)
	case stepStackExport:
		return nil, runStackExportStep(ctx, c)
	case stepStackImport:
		return nil, runStackImportStep(ctx, c)
	case stepBackupKeys:
		return nil, runBackupKeysStep(ctx, c, decryptBackupKey, systemFileOps)
	case stepBackupOrigin:
		return runBackupOriginStep(c)
	case stepVPNDevice:
		return runVPNDeviceStep(c)
	case stepVPNMove:
		return runVPNMoveStep(c)
	case stepEndSession:
		return nil, runEndSession(ctx, c, systemSessionOps())
	case stepReleaseInstall, stepReleaseRemove:
		return nil, runReleaseStep(ctx, c)
	}
	return nil, runBuiltin(c, systemAccount)
}

// hostRestoreStep is the step of the restore of a host with this name, nil for another one. Each returns its outcomes.
func hostRestoreStep(name string) func(context.Context, Command) ([]byte, error) {
	switch name {
	case stepRestorePackages:
		return runRestorePackagesStep
	case stepRestoreRecipes:
		return runRestoreRecipesStep
	case stepRestoreAccounts:
		return runRestoreAccountsStep
	case stepRestoreData:
		return runRestoreDataStep
	case stepRestoreServices:
		return runRestoreServicesStep
	case stepRestoreQhost:
		return runRestoreQhostStep
	case stepRestoreDeploy:
		return runRestoreDeployStep
	case stepRestoreStacks:
		return runRestoreStacksStep
	case stepRestoreSSHKeys:
		return runRestoreSSHKeysStep
	case stepRestoreStations:
		return runRestoreStationsStep
	}
	return nil
}

func systemCommand(ctx context.Context, c Command) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	if len(c.Secret) > 0 {
		cmd.Stdin = bytes.NewReader(c.Secret)
	}
	return cmd
}

func validateCommand(c Command) error {
	if len(c.Argv) == 0 || c.Argv[0] == "" {
		return fmt.Errorf("a command has no program")
	}
	if c.Builtin && !builtinSteps[c.Argv[0]] {
		return fmt.Errorf("unknown built-in step %q"+reasonOwnSteps, c.Argv[0])
	}
	for _, a := range c.Argv {
		if bytes.IndexByte([]byte(a), 0) >= 0 {
			return fmt.Errorf("an argument of %s contains a NUL byte"+reasonNULByte, c.Argv[0])
		}
		if len(c.Secret) > 0 && bytes.Contains([]byte(a), c.Secret) {
			return fmt.Errorf("a secret must not be part of the arguments of %s"+reasonSecretInArg, c.Argv[0])
		}
	}
	if len(c.Secret) > 0 && bytes.Contains([]byte(c.label()), c.Secret) {
		return fmt.Errorf("the placeholder of %s contains the secret", c.Argv[0])
	}
	return nil
}
