package hostadmin

import (
	"encoding/binary"
	"errors"
	"slices"
)

// The names of the extended attributes that hold the POSIX ACLs of a file.
const (
	XattrACLAccess  = "system.posix_acl_access"
	XattrACLDefault = "system.posix_acl_default"
)

// Permission bits of an ACL entry.
const (
	ACLRead    uint16 = 4
	ACLWrite   uint16 = 2
	ACLExecute uint16 = 1
)

const (
	aclVersion = 2
	aclHeader  = 4
	aclEntry   = 8

	tagUserObj  uint16 = 0x01
	tagUser     uint16 = 0x02
	tagGroupObj uint16 = 0x04
	tagGroup    uint16 = 0x08
	tagMask     uint16 = 0x10
	tagOther    uint16 = 0x20

	undefinedID = 0xffffffff
)

// ACLID is one named entry of an ACL: the numeric user or group id and its permission bits.
type ACLID struct {
	ID   uint32
	Perm uint16
}

// RawACL is an ACL in the form the kernel keeps it. User, Group and Other are the owner, the owning group and
// everyone else; Mask is nil when the ACL has no named entry. With a mask, Group is what the owning group is
// granted before the mask limits it, and the group bits of the file mode are the mask.
type RawACL struct {
	User, Group, Other uint16
	Mask               *uint16
	Users, Groups      []ACLID
}

var errBadACL = errors.New("the ACL is not in a form qhost understands")

// DecodeACL parses the value of an ACL extended attribute.
func DecodeACL(b []byte) (RawACL, error) {
	if len(b) < aclHeader || (len(b)-aclHeader)%aclEntry != 0 || binary.LittleEndian.Uint32(b) != aclVersion {
		return RawACL{}, errBadACL
	}
	var a RawACL
	seen := map[uint16]bool{}
	for p := aclHeader; p < len(b); p += aclEntry {
		tag, perm, id := binary.LittleEndian.Uint16(b[p:]), binary.LittleEndian.Uint16(b[p+2:]), binary.LittleEndian.Uint32(b[p+4:])
		if perm&^7 != 0 || (tag != tagUser && tag != tagGroup && seen[tag]) {
			return RawACL{}, errBadACL
		}
		seen[tag] = true
		if !a.add(tag, perm, id) {
			return RawACL{}, errBadACL
		}
	}
	if !seen[tagUserObj] || !seen[tagGroupObj] || !seen[tagOther] || (a.Mask == nil) != (len(a.Users)+len(a.Groups) == 0) {
		return RawACL{}, errBadACL
	}
	return a, nil
}

// add stores one entry; it reports false for a tag that is none of the six.
func (a *RawACL) add(tag, perm uint16, id uint32) bool {
	switch tag {
	case tagUser:
		a.Users = append(a.Users, ACLID{id, perm})
	case tagGroup:
		a.Groups = append(a.Groups, ACLID{id, perm})
	case tagUserObj:
		a.User = perm
	case tagGroupObj:
		a.Group = perm
	case tagOther:
		a.Other = perm
	case tagMask:
		a.Mask = &perm
	default:
		return false
	}
	return true
}

// Encode returns the extended attribute value, with the entries in the order the kernel requires.
func (a RawACL) Encode() []byte {
	b := binary.LittleEndian.AppendUint32(nil, aclVersion)
	put := func(tag, perm uint16, id uint32) {
		b = binary.LittleEndian.AppendUint16(b, tag)
		b = binary.LittleEndian.AppendUint16(b, perm)
		b = binary.LittleEndian.AppendUint32(b, id)
	}
	sorted := func(l []ACLID) []ACLID {
		l = slices.Clone(l)
		slices.SortFunc(l, func(x, y ACLID) int { return int(x.ID) - int(y.ID) })
		return l
	}
	put(tagUserObj, a.User, undefinedID)
	for _, e := range sorted(a.Users) {
		put(tagUser, e.Perm, e.ID)
	}
	put(tagGroupObj, a.Group, undefinedID)
	for _, e := range sorted(a.Groups) {
		put(tagGroup, e.Perm, e.ID)
	}
	if a.Mask != nil {
		put(tagMask, *a.Mask, undefinedID)
	}
	put(tagOther, a.Other, undefinedID)
	return b
}
