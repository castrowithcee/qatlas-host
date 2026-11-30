package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const orphanIDsName = "deploy-orphan-ids"

// orphanIDsTransition hands the user and group number of the account qhost-deploy of earlier releases back to root:
// the configuration folder of the deploy services and, in the bound stack folders of the system engine, every entry
// with that number outside the data folders. The number is the owner or group of the configuration folder when no
// account or group has it, or when it is the one of qhost-deploy, which 'update migrate' removes after the run; any
// other number stays. A stack folder whose data folders cannot be told is left as it is and reported, and the
// configuration folder, which names the number, stays too, so that the step is still pending, and the step fails with
// the folders and the reason. Entries in the configuration folder that carry the number go to root before the folder
// itself. The step is done when the configuration folder names no such number, which is why it changes that folder
// last. It follows no link and keeps every mode. The configuration folder is backed up with its contents; the owner
// and group of each entry it changes in a stack folder are taken back one by one.
var orphanIDsTransition = transition{
	name: orphanIDsName,
	done: func(_ context.Context, root string) (bool, error) {
		ids, err := deployHost(root).OrphanIDs()
		return ids.None(), err
	},
	apply: func(ctx context.Context, root string) error {
		h := undoableChowns(ctx, deployHost(root))
		ids, err := h.OrphanIDs()
		if err != nil || ids.None() {
			return err
		}
		report := reportOf(ctx)
		var unjudged []string
		for _, dir := range service.BoundDirs(filepath.Join(root, service.DefaultStateDir)) {
			keep, err := dataPaths(filepath.Join(root, dir))
			if err != nil {
				_, _ = fmt.Fprintf(report, "%s: left %q as it is: %s\n", orphanIDsName, dir, err)
				unjudged = append(unjudged, fmt.Sprintf("%q: %s", dir, err))
				continue
			}
			n, err := h.ReleaseOrphans(ids, dir, keep)
			if err != nil {
				return fmt.Errorf("%q: %w", dir, err)
			}
			if n > 0 {
				_, _ = fmt.Fprintf(report, "%s: gave %d entries of %q to root\n", orphanIDsName, n, dir)
			}
		}
		if len(unjudged) > 0 {
			return fmt.Errorf("left stack folders as they are, so /etc/qhost-deploy keeps its number and the step stays pending: %s",
				strings.Join(unjudged, "; "))
		}
		n, err := h.ReleaseConfigDir(ids)
		if n > 0 {
			_, _ = fmt.Fprintf(report, "%s: gave %d entries of /etc/qhost-deploy to root\n", orphanIDsName, n)
		}
		return err
	},
	paths: func(context.Context, string) ([]string, []string) { return []string{"/etc/qhost-deploy"}, nil },
}

// undoableChowns is h whose every change of an owner registers its own undo with the owner and group before.
func undoableChowns(ctx context.Context, h deploysetup.Host) deploysetup.Host {
	chown, lstat := h.Chown, h.Lstat
	if chown == nil {
		chown = os.Lchown
	}
	if lstat == nil {
		lstat = os.Lstat
	}
	h.Chown = func(p string, uid, gid int) error {
		info, err := lstat(p)
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("no owner of %s", p)
		}
		if err := chown(p, uid, gid); err != nil {
			return err
		}
		onUndo(ctx, func(context.Context) error { return chown(p, int(st.Uid), int(st.Gid)) })
		return nil
	}
	return h
}

// dataPaths lists the paths below the stack folder dir that hold data and stay as they are: <stack>/data and the
// sources of the bind mounts of every stack. A folder without stacks has none. It fails when a stack cannot be
// read, because its bind mounts are not known then.
func dataPaths(dir string) ([]string, error) {
	list, err := stacks.Load(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var keep []string
	for _, st := range list {
		if st.Err != nil {
			return nil, fmt.Errorf("stack %s cannot be read: %w", st.Name, st.Err)
		}
		keep = append(keep, st.RepoPath("data"))
		for _, bm := range st.BindMounts {
			keep = append(keep, st.RepoPath(bm))
		}
	}
	return keep, nil
}

// orphanIDsPending says what the step still has to hand back, for 'qhost status'; empty when nothing.
func orphanIDsPending(root string) string {
	ids, err := deployHost(root).OrphanIDs()
	if err != nil || ids.None() {
		return ""
	}
	var parts []string
	if ids.UID >= 0 {
		parts = append(parts, fmt.Sprintf("owner %d", ids.UID))
	}
	if ids.GID >= 0 {
		parts = append(parts, fmt.Sprintf("group %d", ids.GID))
	}
	return "/etc/qhost-deploy has " + strings.Join(parts, " and ") + " of the account qhost-deploy of earlier releases"
}
