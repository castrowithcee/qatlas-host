package cli

import (
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// aclLines lists an ACL in the familiar getfacl form, base entries included, in the order user, named users,
// group, named groups, mask, other. A named entry or the group that the mask limits shows what it really grants.
func aclLines(a *hostadmin.ACLSet) []string {
	if a == nil {
		return nil
	}
	line := func(kind, name string, p hostadmin.ACLPerms, limited bool, eff hostadmin.ACLPerms) string {
		s := fmt.Sprintf("%s:%s:%s", kind, name, p)
		if limited && eff != p {
			s += " (effective " + eff.String() + ")"
		}
		return s
	}
	eff := a.Group
	if a.Mask != nil {
		eff = a.Group.And(*a.Mask)
	}
	out := []string{line("user", "", a.Owner, false, a.Owner)}
	for _, kind := range []string{"user", "group"} {
		if kind == "group" {
			out = append(out, line("group", "", a.Group, a.Mask != nil, eff))
		}
		for _, e := range a.Entries {
			if e.Kind == kind {
				out = append(out, line(kind, e.Name, e.Perms, true, e.Effective))
			}
		}
	}
	if a.Mask != nil {
		out = append(out, line("mask", "", *a.Mask, false, *a.Mask))
	}
	return append(out, line("other", "", a.Other, false, a.Other))
}
