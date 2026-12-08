package hostchange

import (
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// stepFolderACLGroup runs after the chmod of folder.set-permissions on the folder Argv[1]; Argv[2] is recursive
// or once. With an ACL, chmod sets the mask instead of the owning group, so the requested group level would
// otherwise cap the named entries and leave the owning group with whatever it had. The step gives the owning
// group the level chmod left in the group bits and widens the mask to still cover every named entry, so that no
// entry of the ACL loses a right unnoticed. It does nothing for an entry without a named ACL entry.
const stepFolderACLGroup = "folder-acl-group"

// aclGroupCommand is the step after the chmod of a folder change.
func aclGroupCommand(path string, recursive bool) Command {
	scope := aclOnce
	if recursive {
		scope = optionRecursive
	}
	return Command{Argv: []string{stepFolderACLGroup, path, scope}, Builtin: true}
}

func runACLGroup(c Command, ops aclOps) error {
	if len(c.Argv) != 3 || (c.Argv[2] != optionRecursive && c.Argv[2] != aclOnce) {
		return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	if err := checkFolderPath(c.Argv[1]); err != nil {
		return err
	}
	entries, err := collectTree(c.Argv[1], c.Argv[2] == optionRecursive, false)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Kind == "link" {
			continue
		}
		if err := keepGroupACL(ops, e); err != nil {
			return fmt.Errorf("keep the ACL of %s: %w", e.Path, err)
		}
	}
	return nil
}

// keepGroupACL takes the group level from the mode of e, which chmod has just set, and widens the mask.
func keepGroupACL(ops aclOps, e folderEntry) error {
	value, err := ops.get(e.Path, hostadmin.XattrACLAccess)
	if err != nil || value == nil {
		return err
	}
	a, err := hostadmin.DecodeACL(value)
	if err != nil || a.Mask == nil {
		return err
	}
	a.Group = uint16(e.Mode >> 3 & 7)
	mask := a.Group
	for _, n := range append(append([]hostadmin.ACLID{}, a.Users...), a.Groups...) {
		mask |= n.Perm
	}
	a.Mask = &mask
	return ops.set(e.Path, hostadmin.XattrACLAccess, a.Encode())
}

// captureACLs reads the ACLs of the entries that have any, to put them back exactly. A file system without ACLs
// has none to keep.
func captureACLs(ops aclOps, entries []folderEntry) ([]aclEntryState, error) {
	var out []aclEntryState
	for _, e := range entries {
		st, err := readACLEntry(ops, e)
		if errors.Is(err, unix.ENOTSUP) {
			return nil, nil
		}
		if err != nil {
			return nil, Refusef("the ACLs of %s cannot be read: %v", e.Path, err)
		}
		if st.Access != nil || st.Default != nil {
			out = append(out, st)
		}
	}
	return out, nil
}

// aclRestoreCommands puts the recorded ACLs back after owner and mode.
func aclRestoreCommands(st folderState) ([]Command, error) {
	if len(st.ACLs) == 0 {
		return nil, nil
	}
	as := aclState{Path: st.Path, Recursive: st.Recursive, Entries: st.ACLs}
	if err := validateACLState(as); err != nil {
		return nil, err
	}
	input, err := json.Marshal(as)
	if err != nil {
		return nil, err
	}
	return []Command{{Argv: []string{stepFolderACLRestore, st.Path}, Builtin: true, Secret: input, SecretLabel: "<recorded ACLs>"}}, nil
}
