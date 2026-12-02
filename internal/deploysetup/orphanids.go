package deploysetup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

// OrphanIDs are the user and group number that the account qhost-deploy of earlier releases leaves behind: the
// owner and group of the configuration folder (see Host.OrphanIDs). A field is -1 when there is none.
type OrphanIDs struct {
	UID, GID int
}

// None reports whether there is no number left behind.
func (o OrphanIDs) None() bool { return o.UID < 0 && o.GID < 0 }

// OrphanIDs reads the numbers from the configuration folder /etc/qhost-deploy. A number counts when no account or
// group has it, or when it is the one of the user or group qhost-deploy of earlier releases, which RemoveOldAccount
// removes only after the transitions; one a later account or group has cannot be told from a rightful owner. A
// missing folder, a link or a folder of root has none.
func (h Host) OrphanIDs() (OrphanIDs, error) {
	none := OrphanIDs{UID: -1, GID: -1}
	info, err := h.lstat(h.path(configDir))
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return none, nil
	}
	accounts, err := h.readAccounts()
	if err != nil {
		return none, err
	}
	groups, err := h.readGroupDB()
	if err != nil {
		return none, err
	}
	out := none
	if a, ok := accounts[Service]; ok && a.uid == st.Uid || !hasUID(accounts, st.Uid) {
		out.UID = int(st.Uid)
	}
	if g, ok := groups[Service]; ok && g.gid == st.Gid || !hasGID(groups, st.Gid) {
		out.GID = int(st.Gid)
	}
	return out, nil
}

func hasUID(accounts map[string]account, uid uint32) bool {
	for _, a := range accounts {
		if a.uid == uid {
			return true
		}
	}
	return false
}

func hasGID(groups map[string]group, gid uint32) bool {
	for _, g := range groups {
		if g.gid == gid {
			return true
		}
	}
	return false
}

// ReleaseOrphans gives the entries of the folder dir (a host path) that carry a number of ids to root: owner and
// group are changed separately, and only the number that is left behind, never another one. Mode stays. It
// changes the links themselves, descends into no linked folder and never leaves dir. keep lists the paths below
// dir, with slashes, that are not touched with everything below them: data folders and the sources of bind mounts.
// It returns how many entries it changed. A missing dir, or one that is a link, has nothing to do.
func (h Host) ReleaseOrphans(ids OrphanIDs, dir string, keep []string) (int, error) {
	return h.releaseBelow(ids, dir, keep, true)
}

// releaseBelow is ReleaseOrphans; without withTop the folder dir itself is left as it is.
func (h Host) releaseBelow(ids OrphanIDs, dir string, keep []string, withTop bool) (int, error) {
	n := 0
	err := h.walkBelow(dir, keep, withTop, func(p string, st *syscall.Stat_t) error {
		uid, gid := ids.release(st)
		if uid < 0 && gid < 0 {
			return nil
		}
		n++
		return h.chown(p, uid, gid)
	})
	return n, err
}

// walkBelow calls visit with the host path and the owner of dir and every entry below it, without following a
// link, a folder before what it holds. Paths below dir in keep (with slashes) are skipped with everything below
// them. A missing dir, or one that is no folder, has nothing to visit. Without withTop dir itself is not visited.
func (h Host) walkBelow(dir string, keep []string, withTop bool, visit func(p string, st *syscall.Stat_t) error) error {
	top := h.path(dir)
	info, err := h.lstat(top)
	if err != nil || !info.IsDir() {
		return ignoreMissing(err)
	}
	return filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(top, p)
		if err != nil {
			return err
		}
		if rel == "." && !withTop {
			return nil
		}
		if rel != "." && slices.Contains(keep, filepath.ToSlash(rel)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := h.lstat(p)
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("no owner of %s", p)
		}
		return visit(p, st)
	})
}

// ReleaseConfigDir gives /etc/qhost-deploy to root and the group of root with mode 0755, after the entries in it
// that carry a number of ids (the way ReleaseOrphans does, nothing kept), so that a failure below leaves the number
// at the folder. Only a real folder is changed. It returns how many entries below the folder it changed.
func (h Host) ReleaseConfigDir(ids OrphanIDs) (int, error) {
	p := h.path(configDir)
	info, err := h.lstat(p)
	if err != nil || !info.IsDir() {
		return 0, ignoreMissing(err)
	}
	n, err := h.releaseBelow(ids, configDir, nil, false)
	if err != nil {
		return n, err
	}
	if err := h.chown(p, 0, 0); err != nil {
		return n, err
	}
	return n, os.Chmod(p, configDirMode)
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// release returns the new owner and group of an entry with st: 0 for each number that is left behind, -1 to keep.
func (o OrphanIDs) release(st *syscall.Stat_t) (uid, gid int) {
	uid, gid = -1, -1
	if o.UID >= 0 && int(st.Uid) == o.UID {
		uid = 0
	}
	if o.GID >= 0 && int(st.Gid) == o.GID {
		gid = 0
	}
	return uid, gid
}
