package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// runStackRestoreStep runs one step of the restore of a stack. Whatever fails after the stop leaves the stack stopped.
func runStackRestoreStep(c Command) error {
	bad := wrongStepArgs(c)
	if len(c.Argv) < 2 || !restoreStack.MatchString(c.Argv[1]) {
		return bad
	}
	stack := c.Argv[1]
	switch {
	case c.Argv[0] == stepStackRestoreStop && len(c.Argv) == 2:
		ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
		defer cancel()
		return stackRestore.Stop(ctx, stack)
	case c.Argv[0] == stepStackRestoreCreate:
		ctx, cancel := context.WithTimeout(context.Background(), stackCreateTimeout)
		defer cancel()
		return haltAfter(stack, createStack(ctx, stack, c.Argv[2:]))
	case c.Argv[0] == stepStackRestoreData && len(c.Argv) == 3 && checkCleanPath(c.Argv[2]) == nil:
		ctx, cancel := context.WithTimeout(context.Background(), stackDataTimeout)
		defer cancel()
		return haltAfter(stack, replaceStackData(ctx, RestoreStage+c.Argv[2], c.Argv[2]))
	case c.Argv[0] == stepStackDumpLoad && len(c.Argv) == 3 && restoreService.MatchString(c.Argv[2]):
		ctx, cancel := context.WithTimeout(context.Background(), stackLoadTimeout)
		defer cancel()
		return haltAfter(stack, stackRestore.LoadDump(ctx, stack, c.Argv[2]))
	case len(c.Argv) == 2:
		return startRestored(c)
	}
	return bad
}

// startRestored starts the stack at the end of the restore, with its first run when it was never deployed.
func startRestored(c Command) error {
	stack := c.Argv[1]
	switch c.Argv[0] {
	case stepStackRestoreStart:
		ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
		defer cancel()
		return haltAfter(stack, because("the stack did not start or its check failed after the restore", stackRestore.Start(ctx, stack)))
	case stepStackRestoreFirst:
		ctx, cancel := context.WithTimeout(context.Background(), stackDataTimeout)
		defer cancel()
		return haltAfter(stack, because("the first run of the stack did not succeed after the restore", stackRestore.FirstRun(ctx, stack)))
	}
	return wrongStepArgs(c)
}

func wrongStepArgs(c Command) error {
	return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
}

// because puts what went wrong before err.
func because(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", what, err)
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
		"or start it as it is with 'sudo qhost stack start %s', or with 'sudo qhost stack deploy %s' when it was never deployed", err, stack, stack, stack)
}

// createStack has the deploy service create the stack and requires each of the volumes where the restore fills it.
func createStack(ctx context.Context, stack string, volumes []string) error {
	have, err := stackRestore.Create(ctx, stack)
	if err != nil {
		return err
	}
	for _, name := range volumes {
		if !slices.Contains(have, StackVolume{Name: name, Mountpoint: volumeData(name)}) {
			return fmt.Errorf("the volume %s was not created in %s; only volumes there can be restored", name, dockerVolumes)
		}
	}
	return nil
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
