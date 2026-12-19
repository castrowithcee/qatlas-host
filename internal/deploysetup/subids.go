package deploysetup

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// CheckEngineIDs refuses the ID mapping a deploy service names for the rootless engine of user unless it is one the
// system gives that user: root of the containers is the user, and every other ID lies in a range of the user in
// /etc/subuid and /etc/subgid that holds no other account. The service runs as that user, so its word alone must never
// decide which accounts of the host root writes files for.
func (h Host) CheckEngineIDs(user string, uid, gid idmap.Map) error {
	users, err := h.readAccounts()
	if err != nil {
		return err
	}
	groups, err := h.readGroupDB()
	if err != nil {
		return err
	}
	a, ok := users[user]
	if !ok || a.uid == 0 || a.gid == 0 {
		return fmt.Errorf("the user %s cannot own a rootless engine", user)
	}
	others := map[string]uint32{}
	for name, o := range users {
		if o.uid != a.uid {
			others[name] = o.uid
		}
	}
	if err := h.checkRange("/etc/subuid", user, a.uid, a.uid, uid, others); err != nil {
		return err
	}
	others = map[string]uint32{}
	for name, g := range groups {
		if g.gid != a.gid {
			others[name] = g.gid
		}
	}
	return h.checkRange("/etc/subgid", user, a.uid, a.gid, gid, others)
}

// checkRange checks one mapping against the file of its ranges; own is the ID of the user or its group, others are the
// IDs of every other account or group.
func (h Host) checkRange(file, user string, uid, own uint32, m idmap.Map, others map[string]uint32) error {
	m, err := idmap.Check(m)
	if err != nil {
		return err
	}
	if root, ok := m.Outside(0); !ok || root != uint64(own) {
		return fmt.Errorf("root of the containers is not %s", user)
	}
	ranges := []idmap.Range{{Outside: uint64(own), Count: 1}}
	bad := false
	err = h.readColon(file, 3, func(f []string) {
		if f[0] != user && f[0] != strconv.FormatUint(uint64(uid), 10) {
			return
		}
		start, err1 := strconv.ParseUint(f[1], 10, 32)
		count, err2 := strconv.ParseUint(f[2], 10, 32)
		bad = bad || errors.Join(err1, err2) != nil
		ranges = append(ranges, idmap.Range{Outside: start, Count: count})
	})
	if err != nil {
		return err
	}
	if bad || !idmap.Covers(ranges, m) {
		return fmt.Errorf("the IDs of the engine are not those %s gives %s; restart the rootless Docker engine of %s when the file has changed", file, user, user)
	}
	for name, id := range others {
		if _, ok := m.Inside(uint64(id)); ok {
			return fmt.Errorf("the range of %s in %s holds the ID %d of %s; give the user a range of its own", user, file, id, name)
		}
	}
	return nil
}
