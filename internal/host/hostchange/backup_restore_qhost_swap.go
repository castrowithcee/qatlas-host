package hostchange

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"

	"golang.org/x/sys/unix"
)

// The exchange of the state and the configuration of qhost while the host service is stopped. Every change registers its
// way back, so a failure at any point puts all of it back and the service runs with what it had.

// exchange stops the service, puts the prepared parts in place and starts it. It does not end half done when the caller
// is interrupted.
func (r *qhostRestore) exchange(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	if err := qhostService(ctx, "stop"); err != nil {
		return errors.Join(fmt.Errorf("%w; nothing was changed", err), qhostService(ctx, "start"))
	}
	err := r.place(ctx)
	if err == nil {
		err = startQhost(ctx)
	}
	if err != nil {
		return r.putBack(ctx, err)
	}
	for _, p := range []string{qhostConfigDir + "/schedule.json", deployConfigDir + "/window.json"} {
		if slices.Contains(r.files, p) {
			if err := qhostRestorer.MoveTimers(ctx); err != nil {
				r.taken[p] = "in place, but " + err.Error() + "; set the schedule again with 'qhost schedule set'"
			}
		}
	}
	return nil
}

func qhostService(ctx context.Context, verb string) error {
	if out, err := restoreRun(ctx, []string{"systemctl", verb, qhostUnit}); err != nil {
		return fmt.Errorf("systemctl %s %s: %s", verb, qhostUnit, oneLine(string(out)+" "+err.Error()))
	}
	return nil
}

func startQhost(ctx context.Context) error {
	if err := qhostService(ctx, "start"); err != nil {
		return err
	}
	return because("the host service does not answer after its start", qhostRestorer.Answers(ctx))
}

// putBack undoes the exchange in reverse and starts the service with the previous state.
func (r *qhostRestore) putBack(ctx context.Context, cause error) error {
	errs := []error{qhostService(ctx, "stop")}
	for _, undo := range slices.Backward(r.undo) {
		errs = append(errs, undo(ctx))
	}
	if err := errors.Join(errs...); err != nil {
		return errors.Join(fmt.Errorf("%w; NOT ALL of the previous state could be put back: %w; what is missing lies below %s. Move it back while %s is stopped, then start it",
			cause, err, path.Join(replacedDir, r.snapshot), qhostUnit), qhostService(ctx, "start"))
	}
	if err := startQhost(ctx); err != nil {
		return fmt.Errorf("%w; the previous state is back, but the host service did not start with it: %w", cause, err)
	}
	return fmt.Errorf("%w; the previous state is back and the host service runs with it, so the step can run again", cause)
}

// place exchanges the parts of the state folder, the files of the configuration and the machine key, and marks what was
// taken over.
func (r *qhostRestore) place(ctx context.Context) error {
	keep := path.Join(restoreRoot, replacedDir, r.snapshot, qhostStateDir)
	if err := os.MkdirAll(keep, 0o700); err != nil {
		return err
	}
	for _, n := range r.names {
		here, to := path.Join(restoreRoot, qhostStateDir, n), path.Join(keep, n)
		if lstatOK(to) {
			// An interrupted run kept the one of this server; what is in its place is from that run.
			if err := os.RemoveAll(here); err != nil {
				return err
			}
			if _, err := relocate(ctx, to, here); err != nil {
				return err
			}
		}
		if lstatOK(here) {
			if err := r.move(ctx, here, to); err != nil {
				return err
			}
		}
		if from := path.Join(r.next, "state", n); lstatOK(from) {
			if err := r.move(ctx, from, here); err != nil {
				return err
			}
		}
	}
	for _, p := range r.files {
		if err := r.placeFile(ctx, p); err != nil {
			return err
		}
	}
	if err := r.placeKey(ctx); err != nil {
		return err
	}
	for id := range r.taken {
		if err := r.mark(id); err != nil {
			return err
		}
	}
	return nil
}

func lstatOK(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// move is relocate with its way back.
func (r *qhostRestore) move(ctx context.Context, from, to string) error {
	moved, err := relocate(ctx, from, to)
	if moved {
		r.undo = append(r.undo, func(ctx context.Context) error {
			if err := os.RemoveAll(from); err != nil {
				return err
			}
			_, err := relocate(ctx, to, from)
			return err
		})
	}
	return err
}

// relocate moves from to the free place to, also across file systems, with the labels of that place. moved says that to
// is complete, also when an error left something of from.
func relocate(ctx context.Context, from, to string) (moved bool, err error) {
	if err := os.MkdirAll(path.Dir(to), 0o700); err != nil {
		return false, err
	}
	dir, name, err := openParentDir(to)
	if err != nil {
		return false, err
	}
	defer unix.Close(dir)
	var p placement
	err = p.move(ctx, from, dir, name, to)
	if moved = p.added > 0; err == nil {
		err = os.RemoveAll(from)
	}
	return moved, err
}

// placeFile puts one file of the configuration in place and keeps the one of this server. The first one kept stays.
func (r *qhostRestore) placeFile(ctx context.Context, p string) error {
	if err := r.configFolder(path.Dir(p)); err != nil {
		return err
	}
	kept := exists(path.Join(replacedDir, r.snapshot, p))
	placed := placement{may: func(string) bool { return true }, save: r.keep}
	r.undo = append(r.undo, func(context.Context) error {
		err := r.takeBack(placed)
		if err == nil && !kept {
			err = os.RemoveAll(path.Join(restoreRoot, replacedDir, r.snapshot, p))
		}
		return err
	})
	if err := (&ownedCopy{Dir: r.next + p}).placeInto(ctx, p, &placed); err != nil {
		return err
	}
	if len(placed.conflicts) > 0 {
		return fmt.Errorf("%s is no plain file here", p)
	}
	return nil
}

// configFolder makes a missing folder of the configuration with the rights its first writer would give it.
func (r *qhostRestore) configFolder(dir string) error {
	if exists(dir) {
		return nil
	}
	full, gid, mode := path.Join(restoreRoot, dir), 0, os.FileMode(0o755)
	if dir != deployConfigDir {
		gid, mode = r.gid, 0o750
	}
	return errors.Join(os.MkdirAll(full, mode), restoreChown(full, 0, gid), os.Chmod(full, mode))
}

// placeKey gives this host the machine key of the vault that is in place now.
func (r *qhostRestore) placeKey(ctx context.Context) error {
	if !r.newKey {
		return nil
	}
	old, err := qhostRestorer.MachineKey()
	if err != nil {
		return because("read the machine key of this host", err)
	}
	r.undo = append(r.undo, func(ctx context.Context) error {
		return because("put the machine key of this host back", qhostRestorer.SetMachineKey(ctx, old))
	})
	return because("store the new machine key", qhostRestorer.SetMachineKey(ctx, r.machineKey))
}

// mark records that the entry was taken over.
func (r *qhostRestore) mark(id string) error {
	p := takenPath(r.snapshot, id)
	if err := createFile(p, nil); err != nil {
		return because("mark "+id+" as taken over", err)
	}
	r.undo = append(r.undo, func(context.Context) error { return os.Remove(path.Join(restoreRoot, p)) })
	return nil
}
