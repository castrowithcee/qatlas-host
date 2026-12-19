package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// runStackRestoreStep runs one step of the restore of a stack: the stack, the engine of a rootless one and what the step
// takes. Whatever fails after the stop leaves the stack stopped.
func runStackRestoreStep(c Command) error {
	if len(c.Argv) < 2 || !restoreStack.MatchString(c.Argv[1]) {
		return wrongStepArgs(c)
	}
	s, rest := restoredStack{name: c.Argv[1]}, c.Argv[2:]
	if len(rest) > 0 && strings.HasPrefix(rest[0], RootlessPrefix) {
		s.engine, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 || c.Argv[0] == stepStackRestoreCreate {
		return s.fill(c, rest)
	}
	return s.stopOrStart(c)
}

// restoredStack is the stack of a step and its engine, which is empty for the system engine.
type restoredStack struct{ engine, name string }

// fill creates the stack or brings a part of its data back, which args name.
func (s restoredStack) fill(c Command, args []string) error {
	switch {
	case c.Argv[0] == stepStackRestoreCreate && (s.engine == "" || len(args) > 0):
		ctx, cancel := context.WithTimeout(context.Background(), stackCreateTimeout)
		defer cancel()
		return s.haltAfter(s.create(ctx, args))
	case c.Argv[0] == stepStackRestoreData && s.engine == "" && len(args) == 1 && checkCleanPath(args[0]) == nil:
		ctx, cancel := context.WithTimeout(context.Background(), stackDataTimeout)
		defer cancel()
		return s.haltAfter(replaceStackData(ctx, RestoreStage+args[0], args[0]))
	case c.Argv[0] == stepStackDumpLoad && len(args) == 1 && restoreService.MatchString(args[0]):
		ctx, cancel := context.WithTimeout(context.Background(), stackLoadTimeout)
		defer cancel()
		return s.haltAfter(stackRestore.LoadDump(ctx, s.engine, s.name, args[0]))
	}
	return wrongStepArgs(c)
}

// stopOrStart stops the stack before the restore or starts it at its end, with its first run when it was never deployed.
func (s restoredStack) stopOrStart(c Command) error {
	switch c.Argv[0] {
	case stepStackRestoreStop:
		ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
		defer cancel()
		return stackRestore.Stop(ctx, s.engine, s.name)
	case stepStackRestoreStart:
		ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
		defer cancel()
		return s.haltAfter(because("the stack did not start or its check failed after the restore", stackRestore.Start(ctx, s.engine, s.name)))
	case stepStackRestoreFirst:
		ctx, cancel := context.WithTimeout(context.Background(), stackDataTimeout)
		defer cancel()
		return s.haltAfter(because("the first run of the stack did not succeed after the restore", stackRestore.FirstRun(ctx, s.engine, s.name)))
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
func (s restoredStack) haltAfter(err error) error {
	if err == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), stackCallTimeout)
	defer cancel()
	if serr := stackRestore.Stop(ctx, s.engine, s.name); serr != nil {
		return fmt.Errorf("%w; the stack %s could not be stopped again either (%v): stop it with 'sudo qhost stack stop %s' "+
			"before it runs on data that may be only partly restored", err, s.name, serr, s.name)
	}
	return fmt.Errorf("%w; the stack %s stays stopped, since its data may be only partly restored: fix the cause and restore it again, "+
		"or start it as it is with 'sudo qhost stack start %s', or with 'sudo qhost stack deploy %s' when it was never deployed", err, s.name, s.name, s.name)
}

// create has the deploy service create the stack and requires each of the volumes where the restore fills it. For a
// rootless engine the folder of its volumes comes before them.
func (s restoredStack) create(ctx context.Context, volumes []string) error {
	folder := dockerVolumes
	if s.engine != "" {
		folder, volumes = volumes[0], volumes[1:]
	}
	have, err := stackRestore.Create(ctx, s.engine, s.name)
	if err != nil {
		return err
	}
	for _, name := range volumes {
		if !slices.Contains(have, StackVolume{Name: name, Mountpoint: volumeIn(folder, name)}) {
			return fmt.Errorf("the volume %s was not created in %s; only volumes there can be restored", name, folder)
		}
	}
	return nil
}

// replaceStackData empties dest and copies the folder src into it with owner and mode, under the SELinux label dest has.
// dest must not be or lead through a link; a missing dest is created.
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
	label, err := restoreLabels.PlaceLabel(dest)
	if err != nil {
		return err
	}
	if err := runCopy(ctx, []string{"cp", "-a", "-T", "--", src, dest}); err != nil {
		return err
	}
	return restoreLabels.SetTree(ctx, dest, label)
}
