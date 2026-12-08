package uninstall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// planOrders adds, for each order that would take a change back after its deadline, the stop of its timer and the
// removal of its files, so that no timer starts the program after it is gone. The changes then stay as they are; their
// journal entries stay with the journal.
func (h Host) planOrders(plan *Plan, exists func(string) (bool, error), file func(string) error) error {
	ids, err := h.orderIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		paths := roothelper.OrderFiles(id)
		link, timer := paths[0], paths[1]
		if ok, err := exists(timer); err != nil {
			return err
		} else if ok {
			unit := filepath.Base(timer)
			plan.Steps = append(plan.Steps, Step{Command: "systemctl stop " + unit,
				do: func(ctx context.Context) error { return h.run(ctx, "systemctl", "stop", unit) }})
		}
		if err := h.planLink(plan, link); err != nil {
			return err
		}
		for _, p := range paths[1:] {
			if err := file(p); err != nil {
				return err
			}
		}
	}
	plan.Orders = ids
	return nil
}

// orderIDs are the journal ids of the orders that have a unit file or a timer stamp on the host, sorted.
func (h Host) orderIDs() ([]string, error) {
	var ids []string
	for _, dir := range []string{roothelper.DefaultUnitDir, roothelper.DefaultStampDir} {
		entries, err := os.ReadDir(h.path(dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if id, ok := roothelper.OrderID(e.Name()); ok && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// planLink adds the removal of the symbolic link at the host path p if it exists; anything else there is refused.
func (h Host) planLink(plan *Plan, p string) error {
	info, err := os.Lstat(h.path(p))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink == 0:
		return fmt.Errorf("%s is not a symbolic link; nothing was changed", p)
	}
	plan.Steps = append(plan.Steps, Step{Command: "rm " + p, do: func(context.Context) error {
		info, err := os.Lstat(h.path(p))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case info.Mode()&fs.ModeSymlink == 0:
			return fmt.Errorf("%s is not a symbolic link", p)
		}
		return os.Remove(h.path(p))
	}})
	return nil
}
