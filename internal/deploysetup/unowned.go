package deploysetup

import (
	"path/filepath"
	"syscall"
)

// Unowned is an entry of a stack folder whose owner or group has no account or group.
type Unowned struct {
	// Path is the path below the folder, with slashes; "." is the folder itself.
	Path     string
	UID, GID uint32
	// NoUser and NoGroup tell which of the two numbers has no account or group.
	NoUser, NoGroup bool
}

// Exists tells whether an account or group with the number exists.
type Exists func(id uint32) (bool, error)

// unowned judges the owner of st. The first failure of a lookup is returned.
func unowned(st *syscall.Stat_t, user, group Exists) (noUser, noGroup bool, err error) {
	haveUser, err := user(st.Uid)
	if err != nil {
		return false, false, err
	}
	haveGroup, err := group(st.Gid)
	return !haveUser, !haveGroup, err
}

// FindUnowned lists the entries of dir (a host path) whose owner or group has no account or group, the folder
// itself first. It follows no link and leaves out keep, the paths below dir with slashes that hold data and are
// not looked at, with everything below them. It changes nothing.
func (h Host) FindUnowned(dir string, keep []string, user, group Exists) ([]Unowned, error) {
	var out []Unowned
	err := h.walkBelow(dir, keep, true, func(p string, st *syscall.Stat_t) error {
		noUser, noGroup, err := unowned(st, user, group)
		if err != nil || !noUser && !noGroup {
			return err
		}
		rel, err := filepath.Rel(h.path(dir), p)
		if err != nil {
			return err
		}
		out = append(out, Unowned{Path: filepath.ToSlash(rel), UID: st.Uid, GID: st.Gid, NoUser: noUser, NoGroup: noGroup})
		return nil
	})
	return out, err
}

// HandOverUnowned gives the entries FindUnowned lists to uid and gid: owner and group are changed separately and
// only the number without an account or group, never another one. Mode stays. It changes the links themselves
// and descends into no linked folder. It returns how many entries it changed.
func (h Host) HandOverUnowned(dir string, keep []string, user, group Exists, uid, gid int) (int, error) {
	n := 0
	err := h.walkBelow(dir, keep, true, func(p string, st *syscall.Stat_t) error {
		noUser, noGroup, err := unowned(st, user, group)
		if err != nil || !noUser && !noGroup {
			return err
		}
		newUID, newGID := -1, -1
		if noUser {
			newUID = uid
		}
		if noGroup {
			newGID = gid
		}
		n++
		return h.chown(p, newUID, newGID)
	})
	return n, err
}
