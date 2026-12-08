package hostchange

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// The ACL steps change the ACLs of a folder, and of everything below it when asked, through the extended
// attributes the kernel keeps them in, so that no program such as setfacl is needed and the journal can hold
// the exact previous values.
const (
	// stepFolderACLEdit applies the edits Argv[3:] to the folder Argv[1]; Argv[2] is recursive or once.
	stepFolderACLEdit = "folder-acl-edit"
	// stepFolderACLRestore puts every entry of the aclState on standard input back as recorded.
	stepFolderACLRestore = "folder-acl-restore"

	aclOnce = "once"
)

// aclOps is what the ACL steps do on the file system; tests replace it.
type aclOps struct {
	// get returns the attribute value, nil when there is none.
	get    func(path, name string) ([]byte, error)
	set    func(path, name string, value []byte) error
	remove func(path, name string) error
	// chmod sets the permission and special bits of path.
	chmod func(path string, mode uint32) error
}

// orSystem fills what is not set with the real file system.
func (o aclOps) orSystem() aclOps {
	if o.get == nil {
		o.get = hostadmin.Getxattr
	}
	if o.set == nil {
		o.set = func(path, name string, v []byte) error { return unix.Lsetxattr(path, name, v, 0) }
	}
	if o.remove == nil {
		o.remove = func(path, name string) error {
			if err := unix.Lremovexattr(path, name); err != nil && !errors.Is(err, unix.ENODATA) {
				return err
			}
			return nil
		}
	}
	if o.chmod == nil {
		o.chmod = func(path string, mode uint32) error { return unix.Chmod(path, mode) }
	}
	return o
}

// aclEntryState is the state of the ACLs and the mode of one entry before a change: the raw attribute values,
// nil when the entry had none. The mode is kept because taking an ACL away leaves the mask in the group bits.
type aclEntryState struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Mode    uint32 `json:"mode"`
	Access  []byte `json:"access"`
	Default []byte `json:"default"`
}

type aclState struct {
	Path      string          `json:"path"`
	Recursive bool            `json:"recursive"`
	Entries   []aclEntryState `json:"entries"`
}

// readACLEntry reads the ACLs and the mode of one entry. A link has none.
func readACLEntry(ops aclOps, e folderEntry) (aclEntryState, error) {
	st := aclEntryState{Path: e.Path, Kind: e.Kind, Mode: e.Mode}
	if e.Kind == "link" {
		return st, nil
	}
	var err error
	if st.Access, err = ops.get(e.Path, hostadmin.XattrACLAccess); err != nil {
		return st, err
	}
	if e.Kind == "dir" {
		st.Default, err = ops.get(e.Path, hostadmin.XattrACLDefault)
	}
	return st, err
}

func setOrRemove(ops aclOps, path, name string, value []byte) error {
	if value == nil {
		return ops.remove(path, name)
	}
	return ops.set(path, name, value)
}

// restoreACLEntry puts one entry back as recorded. An entry that is gone or has become a link is left alone.
func restoreACLEntry(ops aclOps, st aclEntryState) error {
	info, err := os.Lstat(st.Path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && info.Mode()&fs.ModeSymlink != 0) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := setOrRemove(ops, st.Path, hostadmin.XattrACLAccess, st.Access); err != nil {
		return err
	}
	if err := ops.chmod(st.Path, st.Mode); err != nil {
		return err
	}
	if st.Kind == "dir" {
		return setOrRemove(ops, st.Path, hostadmin.XattrACLDefault, st.Default)
	}
	return nil
}

func validateACLState(st aclState) error {
	if err := checkFolderPath(st.Path); err != nil || len(st.Entries) == 0 || len(st.Entries) > MaxFolderEntries {
		return errors.New("the recorded state of the folder is not usable")
	}
	for _, e := range st.Entries {
		if !usableACLEntry(st.Path, e) {
			return fmt.Errorf("the recorded state of %q is not usable", e.Path)
		}
	}
	return nil
}

func usableACLEntry(root string, e aclEntryState) bool {
	if !lexicallyUnder(root, e.Path) || filepath.Clean(e.Path) != e.Path || e.Mode > 0o7777 ||
		!slices.Contains([]string{"dir", "file", "link", "other"}, e.Kind) || (e.Kind != "dir" && e.Default != nil) ||
		(e.Kind == "link" && e.Access != nil) {
		return false
	}
	for _, raw := range [][]byte{e.Access, e.Default} {
		if _, err := hostadmin.DecodeACL(raw); raw != nil && err != nil {
			return false
		}
	}
	return true
}

func runACLRestore(c Command, ops aclOps) error {
	var st aclState
	if len(c.Argv) != 2 {
		return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	if err := decodeState(c.Secret, &st); err != nil {
		return err
	}
	if err := validateACLState(st); err != nil || st.Path != c.Argv[1] {
		return errors.New("the recorded state of the folder is not usable")
	}
	for _, e := range st.Entries {
		if err := restoreACLEntry(ops, e); err != nil {
			return fmt.Errorf("restore the ACLs of %s: %w", e.Path, err)
		}
	}
	return nil
}

// resolveACLEdits gives every edit the numeric id of its user or group.
func resolveACLEdits(h *hostadmin.Host, edits []aclEdit) ([]idEdit, error) {
	out := make([]idEdit, 0, len(edits))
	for _, e := range edits {
		var id int
		var err error
		if e.Kind == aclKindUser {
			var a hostadmin.Account
			a, err = h.Account(e.Name)
			id = a.UID
		} else {
			var g hostadmin.Group
			g, err = h.Group(e.Name)
			id = g.GID
		}
		if errors.Is(err, hostadmin.ErrNotFound) {
			return nil, Refusef("there is no local %s %s", e.Kind, e.Name)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, idEdit{aclEdit: e, ID: uint32(id)})
	}
	return out, nil
}

func runACLEdit(c Command, ops aclOps, accounts *hostadmin.Host) error {
	if len(c.Argv) < 4 || (c.Argv[2] != optionRecursive && c.Argv[2] != aclOnce) {
		return fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	path := c.Argv[1]
	if err := checkFolderPath(path); err != nil {
		return err
	}
	edits, err := parseACLEdits(c.Argv[3:])
	if err != nil {
		return err
	}
	ids, err := resolveACLEdits(accounts, edits)
	if err != nil {
		return err
	}
	entries, err := collectTree(path, c.Argv[2] == optionRecursive, false)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Kind == "link" {
			continue
		}
		if err := editACLEntry(ops, e, ids); err != nil {
			return fmt.Errorf("change the ACLs of %s: %w", e.Path, err)
		}
	}
	return nil
}

// editACLEntry applies the edits that fit one entry: the access edits to any, the default edits to a folder.
func editACLEntry(ops aclOps, e folderEntry, edits []idEdit) error {
	access, err := ops.get(e.Path, hostadmin.XattrACLAccess)
	if err != nil {
		return err
	}
	base := hostadmin.RawACL{User: uint16(e.Mode >> 6 & 7), Group: uint16(e.Mode >> 3 & 7), Other: uint16(e.Mode & 7)}
	if es := editsOf(edits, aclScopeAccess); len(es) > 0 {
		value, write, err := editACL(access, base, es, false)
		if err != nil {
			return err
		}
		if write {
			if err := setOrRemove(ops, e.Path, hostadmin.XattrACLAccess, value); err != nil {
				return err
			}
		}
	}
	es := editsOf(edits, aclScopeDefault)
	if e.Kind != "dir" || len(es) == 0 {
		return nil
	}
	if access != nil {
		// The default starts from the base entries of the access ACL, not from the mask in the group bits.
		a, err := hostadmin.DecodeACL(access)
		if err != nil {
			return err
		}
		base = hostadmin.RawACL{User: a.User, Group: a.Group, Other: a.Other}
	}
	def, err := ops.get(e.Path, hostadmin.XattrACLDefault)
	if err != nil {
		return err
	}
	value, write, err := editACL(def, base, es, true)
	if err != nil || !write {
		return err
	}
	return setOrRemove(ops, e.Path, hostadmin.XattrACLDefault, value)
}

// aclsRestored checks every recorded entry that still exists against the recorded ACLs and mode.
func aclsRestored(ops aclOps, st aclState) error {
	for _, e := range st.Entries {
		if e.Kind == "link" {
			continue
		}
		now, err := lstatEntry(e.Path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		cur, err := readACLEntry(ops, now)
		if err != nil {
			return err
		}
		if !bytes.Equal(cur.Access, e.Access) || !bytes.Equal(cur.Default, e.Default) || cur.Mode != e.Mode {
			return fmt.Errorf("the ACLs or the mode of %s are not as recorded", e.Path)
		}
	}
	return nil
}

// aclEditsApplied checks that every edit stands on every entry it concerns.
func aclEditsApplied(ops aclOps, entries []aclEntryState, edits []idEdit) error {
	for _, e := range entries {
		if e.Kind == "link" {
			continue
		}
		cur, err := readACLEntry(ops, folderEntry{Path: e.Path, Kind: e.Kind})
		if err != nil {
			return fmt.Errorf("%s cannot be read after the change: %w", e.Path, err)
		}
		if err := aclEditsHold(cur.Access, editsOf(edits, aclScopeAccess)); err != nil {
			return fmt.Errorf("%s: %w", e.Path, err)
		}
		if e.Kind == "dir" {
			if err := aclEditsHold(cur.Default, editsOf(edits, aclScopeDefault)); err != nil {
				return fmt.Errorf("%s: %w", e.Path, err)
			}
		}
	}
	return nil
}
