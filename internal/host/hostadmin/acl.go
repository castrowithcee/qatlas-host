package hostadmin

import (
	"errors"

	"golang.org/x/sys/unix"
)

// ACLPerms is what one ACL entry grants.
type ACLPerms struct {
	Read    bool `json:"read"`
	Write   bool `json:"write"`
	Execute bool `json:"execute"`
}

// ACLPermsOf reads the permission bits of an ACL entry.
func ACLPermsOf(bits uint16) ACLPerms {
	return ACLPerms{Read: bits&ACLRead != 0, Write: bits&ACLWrite != 0, Execute: bits&ACLExecute != 0}
}

// String is the familiar form, such as "rw-".
func (p ACLPerms) String() string {
	s := []byte("---")
	for i, on := range []bool{p.Read, p.Write, p.Execute} {
		if on {
			s[i] = "rwx"[i]
		}
	}
	return string(s)
}

// And is what both grant.
func (p ACLPerms) And(q ACLPerms) ACLPerms {
	return ACLPerms{p.Read && q.Read, p.Write && q.Write, p.Execute && q.Execute}
}

// ACLEntry is one named user or group of an ACL. Effective is what the entry really grants: Perms limited by
// the mask of the ACL.
type ACLEntry struct {
	Kind      string   `json:"kind"` // user or group
	Name      string   `json:"name"`
	Perms     ACLPerms `json:"perms"`
	Effective ACLPerms `json:"effective"`
}

// ACLSet is the ACL of a folder, either the one that applies to the folder or the default for new files.
// Owner, Group and Other are the base entries every ACL has. Mask is set when named entries exist: it limits
// every named entry and the owning group, and the group level of the folder shows it. Group is the
// owning group's own entry, which the mask limits as well.
type ACLSet struct {
	Owner   ACLPerms   `json:"owner"`
	Group   ACLPerms   `json:"group"`
	Other   ACLPerms   `json:"other"`
	Mask    *ACLPerms  `json:"mask,omitempty"`
	Entries []ACLEntry `json:"entries"`
}

// Getxattr reads an extended attribute without following a link; an attribute that is not there is nil.
func Getxattr(path, name string) ([]byte, error) {
	size, err := unix.Lgetxattr(path, name, nil)
	if errors.Is(err, unix.ENODATA) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for {
		buf := make([]byte, size)
		n, err := unix.Lgetxattr(path, name, buf)
		switch {
		case errors.Is(err, unix.ENODATA):
			return nil, nil
		case errors.Is(err, unix.ERANGE):
			size *= 2
			continue
		case err != nil:
			return nil, err
		}
		return buf[:n], nil
	}
}

// fillACL sets the ACL fields of f, which holds the resolved path, when the file system has ACLs.
func (h *Host) fillACL(f *Folder, d *db) {
	f.ACL = h.hasACL(f.Resolved)
	if f.ACL != nil && *f.ACL {
		f.AccessACL = h.readACL(d, f.Resolved, XattrACLAccess)
		f.DefaultACL = h.readACL(d, f.Resolved, XattrACLDefault)
		f.GroupIsMask = f.AccessACL != nil && f.AccessACL.Mask != nil
	}
}

// readACL reads one ACL attribute of path; it is nil when there is none or it cannot be read.
func (h *Host) readACL(d *db, path, attr string) *ACLSet {
	get := h.Getxattr
	if get == nil {
		get = Getxattr
	}
	raw, err := get(path, attr)
	if err != nil || raw == nil {
		return nil
	}
	a, err := DecodeACL(raw)
	if err != nil {
		return nil
	}
	set := &ACLSet{Owner: ACLPermsOf(a.User), Group: ACLPermsOf(a.Group), Other: ACLPermsOf(a.Other), Entries: []ACLEntry{}}
	var mask *ACLPerms
	if a.Mask != nil {
		m := ACLPermsOf(*a.Mask)
		mask = &m
		set.Mask = mask
	}
	add := func(kind, name string, bits uint16) {
		p := ACLPermsOf(bits)
		e := ACLEntry{Kind: kind, Name: name, Perms: p, Effective: p}
		if mask != nil {
			e.Effective = p.And(*mask)
		}
		set.Entries = append(set.Entries, e)
	}
	for _, e := range a.Users {
		add("user", ownerName(d, int(e.ID)), e.Perm)
	}
	for _, e := range a.Groups {
		add("group", d.groupName(int(e.ID)), e.Perm)
	}
	return set
}
