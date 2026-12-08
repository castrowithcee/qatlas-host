package hostchange

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// The scopes and kinds of an ACL edit.
const (
	aclScopeAccess  = "access"
	aclScopeDefault = "default"
	aclKindUser     = "user"
	aclKindGroup    = "group"
	aclWordRemove   = "remove"

	// MaxACLEdits bounds the edits of one change; the plan names every one of them.
	MaxACLEdits = 16
)

// aclEdit is one edit as written in the arguments: "<scope>:<kind>:<name>=<perms>", where perms is three
// characters such as rw- or the word remove.
type aclEdit struct {
	Scope, Kind, Name string
	Perm              uint16
	Remove            bool
}

func (e aclEdit) String() string {
	if e.Remove {
		return fmt.Sprintf("%s:%s:%s=%s", e.Scope, e.Kind, e.Name, aclWordRemove)
	}
	return fmt.Sprintf("%s:%s:%s=%s", e.Scope, e.Kind, e.Name, hostadmin.ACLPermsOf(e.Perm))
}

func parseACLPerm(word string) (uint16, bool) {
	if len(word) != 3 {
		return 0, false
	}
	var bits uint16
	for i, c := range []byte(word) {
		switch {
		case c == "rwx"[i]:
			bits |= []uint16{hostadmin.ACLRead, hostadmin.ACLWrite, hostadmin.ACLExecute}[i]
		case c != '-':
			return 0, false
		}
	}
	return bits, true
}

func parseACLEdit(arg string) (aclEdit, error) {
	spec, perms, ok := strings.Cut(arg, "=")
	parts := strings.Split(spec, ":")
	if !ok || len(parts) != 3 {
		return aclEdit{}, Argf("%q is not an ACL edit of the form <access|default>:<user|group>:<name>=<rwx|remove>", arg)
	}
	e := aclEdit{Scope: parts[0], Kind: parts[1], Name: parts[2]}
	if e.Scope != aclScopeAccess && e.Scope != aclScopeDefault {
		return aclEdit{}, Argf("%q is not an ACL scope (%s or %s)", e.Scope, aclScopeAccess, aclScopeDefault)
	}
	if e.Kind != aclKindUser && e.Kind != aclKindGroup {
		return aclEdit{}, Argf("%q is not an ACL entry kind (%s or %s)", e.Kind, aclKindUser, aclKindGroup)
	}
	if err := checkName(e.Kind, e.Name); err != nil {
		return aclEdit{}, err
	}
	if perms == aclWordRemove {
		e.Remove = true
		return e, nil
	}
	if e.Perm, ok = parseACLPerm(perms); !ok {
		return aclEdit{}, Argf("%q is not a permission set such as rw- or r-x, nor %s", perms, aclWordRemove)
	}
	return e, nil
}

// parseACLEdits parses and checks the edits of a change: not none, not too many, none twice for one entry.
func parseACLEdits(args []string) ([]aclEdit, error) {
	if len(args) == 0 || len(args) > MaxACLEdits {
		return nil, Argf("a change of ACLs needs 1 to %d edits", MaxACLEdits)
	}
	var out []aclEdit
	seen := map[string]bool{}
	for _, a := range args {
		e, err := parseACLEdit(a)
		if err != nil {
			return nil, err
		}
		key := e.Scope + ":" + e.Kind + ":" + e.Name
		if seen[key] {
			return nil, Argf("the ACL entry %s is edited twice", key)
		}
		seen[key] = true
		out = append(out, e)
	}
	return out, nil
}

// idEdit is an edit with its user or group resolved to the numeric id the ACL stores.
type idEdit struct {
	aclEdit
	ID uint32
}

func editsOf(edits []idEdit, scope string) []idEdit {
	var out []idEdit
	for _, e := range edits {
		if e.Scope == scope {
			out = append(out, e)
		}
	}
	return out
}

func entryList(a *hostadmin.RawACL, kind string) *[]hostadmin.ACLID {
	if kind == aclKindUser {
		return &a.Users
	}
	return &a.Groups
}

// applyEdit sets or removes the named entry of one edit; a set entry widens the mask as far as it needs.
func applyEdit(a *hostadmin.RawACL, e idEdit) {
	list := entryList(a, e.Kind)
	i := slices.IndexFunc(*list, func(x hostadmin.ACLID) bool { return x.ID == e.ID })
	switch {
	case e.Remove && i >= 0:
		*list = slices.Delete(*list, i, i+1)
	case e.Remove:
	case i >= 0:
		(*list)[i].Perm = e.Perm
	default:
		*list = append(*list, hostadmin.ACLID{ID: e.ID, Perm: e.Perm})
	}
	if !e.Remove && a.Mask != nil {
		*a.Mask |= e.Perm
	}
}

// editACL applies edits to the ACL value cur (nil when the file has none) and returns the new value. base is
// the owner, group and other of the file, used when cur is nil. write says whether the attribute must be set;
// a nil value with write removes it.
//
// An added or changed entry widens the mask when needed so that it grants what was asked; the mask is never
// narrowed. The first named entry makes the mask the union of the group and all named entries, as setfacl does.
// When the last named entry of an access ACL goes, the group keeps only what the mask allowed it, so nobody
// gains access, and the plain permission bits take over. A default ACL without named entries is removed.
func editACL(cur []byte, base hostadmin.RawACL, edits []idEdit, isDefault bool) (value []byte, write bool, err error) {
	a := base
	if cur != nil {
		if a, err = hostadmin.DecodeACL(cur); err != nil {
			return nil, false, err
		}
	}
	var oldMask *uint16
	if a.Mask != nil {
		m := *a.Mask
		oldMask = &m
	}
	for _, e := range edits {
		applyEdit(&a, e)
	}
	if len(a.Users)+len(a.Groups) == 0 {
		a.Mask = nil
		switch {
		case isDefault:
			return nil, cur != nil, nil
		case oldMask != nil:
			a.Group &= *oldMask
		case cur == nil:
			return nil, false, nil
		}
		return a.Encode(), true, nil
	}
	if a.Mask == nil {
		m := a.Group
		for _, e := range append(slices.Clone(a.Users), a.Groups...) {
			m |= e.Perm
		}
		a.Mask = &m
	}
	out := a.Encode()
	return out, !bytes.Equal(out, cur), nil
}

// aclEditsHold reports whether the ACL value raw carries every edit: an added or changed entry as asked, a
// removed one gone. A file without any ACL carries only removals.
func aclEditsHold(raw []byte, edits []idEdit) error {
	var a hostadmin.RawACL
	if raw != nil {
		var err error
		if a, err = hostadmin.DecodeACL(raw); err != nil {
			return err
		}
	}
	for _, e := range edits {
		i := slices.IndexFunc(*entryList(&a, e.Kind), func(x hostadmin.ACLID) bool { return x.ID == e.ID })
		switch {
		case e.Remove && i >= 0:
			return fmt.Errorf("the %s ACL entry of %s %s is still there", e.Scope, e.Kind, e.Name)
		case !e.Remove && (i < 0 || (*entryList(&a, e.Kind))[i].Perm != e.Perm):
			return fmt.Errorf("the %s ACL entry of %s %s is not as asked", e.Scope, e.Kind, e.Name)
		}
	}
	return nil
}
