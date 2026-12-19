// Package ownermap moves files from the rootless container engine of one host to that of another. A file of such an
// engine belongs to a number of the range of its user, and the same user of a container has another number on another
// host. The package turns the numbers of the old range into the IDs inside the containers, which mean the same
// everywhere, checks that the new range holds them, and lets a process inside the user namespace of the new engine write
// the files (Run and Place), so the kernel itself refuses any owner outside its range.
package ownermap

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// Namespace is the user namespace of the containers of an engine: which ID inside stands for which of the host.
type Namespace struct {
	UID idmap.Map `json:"uid_map"`
	GID idmap.Map `json:"gid_map"`
}

// Equal reports whether both map every ID the same way.
func (n Namespace) Equal(o Namespace) bool { return n.UID.Equal(o.UID) && n.GID.Equal(o.GID) }

// Check normalizes a namespace that comes from a file or an argument. A rootless engine never holds the ID 0 of the
// host, so a mapping that does is refused.
func Check(n Namespace) (Namespace, error) {
	uid, err := idmap.Check(n.UID)
	if err != nil {
		return Namespace{}, fmt.Errorf("the user IDs: %w", err)
	}
	gid, err := idmap.Check(n.GID)
	if err != nil {
		return Namespace{}, fmt.Errorf("the group IDs: %w", err)
	}
	_, rootUID := uid.Inside(0)
	_, rootGID := gid.Inside(0)
	if rootUID || rootGID {
		return Namespace{}, errors.New("the range holds root of the host, so it is not that of a rootless engine")
	}
	return Namespace{UID: uid, GID: gid}, nil
}

// Shift moves owners from the engine From to the engine To.
type Shift struct {
	From Namespace `json:"from"`
	To   Namespace `json:"to"`
}

// The kinds of a number.
const (
	kindUser  = "user"
	kindGroup = "group"
)

// idError is a number that cannot move.
type idError struct {
	kind string
	id   uint32
	// inside is the ID in the containers of a number the new range has no place for; foreign says the old range does not
	// hold the number at all.
	inside  uint64
	foreign bool
}

func (e *idError) Error() string {
	if e.foreign {
		return fmt.Sprintf("the %s ID %d is outside the range of the engine the data comes from", e.kind, e.id)
	}
	return fmt.Sprintf("the %s ID %d, %d in the containers, does not fit into the range of the engine here", e.kind, e.id, e.inside)
}

func (s Shift) to(kind string) idmap.Map {
	if kind == kindGroup {
		return s.To.GID
	}
	return s.To.UID
}

// inside turns the number id of the old host into the ID in the containers, if the new range holds that one.
func (s Shift) inside(kind string, id uint32) (uint32, error) {
	from := s.From.UID
	if kind == kindGroup {
		from = s.From.GID
	}
	in, ok := from.Inside(uint64(id))
	if !ok {
		return 0, &idError{kind: kind, id: id, foreign: true}
	}
	if _, ok := s.to(kind).Outside(in); !ok {
		return 0, &idError{kind: kind, id: id, inside: in}
	}
	return uint32(in), nil
}

// The extended attributes of an ACL and the form the kernel keeps it in: a header with the version, then entries of a
// tag, the permission and an ID, which only the tags of a named user and a named group have.
const (
	xattrACLAccess  = "system.posix_acl_access"
	xattrACLDefault = "system.posix_acl_default"

	aclVersion   = 2
	aclHeader    = 4
	aclEntry     = 8
	aclUserNamed = 0x02
	aclGroupName = 0x08
)

// acl returns the ACL raw with the IDs of its named entries as they are in the containers.
func (s Shift) acl(raw []byte) ([]byte, error) { return s.mapACL(raw, s.inside) }

func (s Shift) mapACL(raw []byte, number func(kind string, id uint32) (uint32, error)) ([]byte, error) {
	if len(raw) < aclHeader || (len(raw)-aclHeader)%aclEntry != 0 || binary.LittleEndian.Uint32(raw) != aclVersion {
		return nil, errors.New("the ACL is not in a form qhost understands")
	}
	out := append([]byte(nil), raw...)
	var errs []error
	for p := aclHeader; p < len(out); p += aclEntry {
		kind := ""
		switch binary.LittleEndian.Uint16(out[p:]) {
		case aclUserNamed:
			kind = kindUser
		case aclGroupName:
			kind = kindGroup
		default:
			continue
		}
		id, err := number(kind, binary.LittleEndian.Uint32(out[p+4:]))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		binary.LittleEndian.PutUint32(out[p+4:], id)
	}
	return out, errors.Join(errs...)
}
